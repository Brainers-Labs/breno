package graph

import (
	"context"
	"crypto/md5"
	"fmt"
	"time"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/graph"
	dbNeo4j "company-brain/api/internal/infrastructure/database/neo4j"
)

type Neo4jRepository struct {
	client       *dbNeo4j.Client
	builder      *CypherBuilder
	mapper       *Mapper
	canonicalizer graph.CanonicalizationService
}

func NewNeo4jRepository(client *dbNeo4j.Client, canonicalizer graph.CanonicalizationService) graph.Repository {
	repo := &Neo4jRepository{
		client:        client,
		builder:       NewCypherBuilder(),
		mapper:        NewMapper(),
		canonicalizer: canonicalizer,
	}

	// Proactively initialize Neo4j indexes and constraints
	go repo.initializeIndexes(context.Background())

	return repo
}

func (r *Neo4jRepository) initializeIndexes(ctx context.Context) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	queries := []string{
		`CREATE CONSTRAINT IF NOT EXISTS FOR (e:Entity) REQUIRE e.id IS UNIQUE`,
		`CREATE CONSTRAINT IF NOT EXISTS FOR (d:Document) REQUIRE d.id IS UNIQUE`,
		`CREATE INDEX IF NOT EXISTS FOR (e:Entity) ON (e.canonical_name)`,
		`CREATE INDEX IF NOT EXISTS FOR (e:Entity) ON (e.type)`,
		`CREATE INDEX IF NOT EXISTS FOR (e:Entity) ON (e.org_id)`,
	}

	for _, q := range queries {
		_, _ = session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
			return tx.Run(ctx, q, nil)
		})
	}
}

func (r *Neo4jRepository) SyncDocument(ctx context.Context, doc *entities.Document) error {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		return tx.Run(ctx, r.builder.MergeDocumentNode(), map[string]interface{}{
			"id":         doc.ID,
			"title":      doc.Title,
			"org_id":     doc.OrgID,
			"status":     doc.Status,
			"created_at": doc.CreatedAt.Format(time.RFC3339),
		})
	})
	return err
}

func (r *Neo4jRepository) SyncEntities(ctx context.Context, version *graph.ProjectionVersion, entities []*entities.AIEntity) error {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	for _, entity := range entities {
		canonicalName := r.canonicalizer.Canonicalize(entity.Name)
		stableID := r.generateStableUUID(entity.DocID, entity.EntityType, canonicalName) // Note: using DocID's org reference or similar. Since AIEntity doesn't store OrgID directly, we query or assume default. We can extract OrgID from PostgreSQL or use doc_id to match.

		_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
			// 1. Merge Entity node
			_, err := tx.Run(ctx, r.builder.MergeEntityNode(), map[string]interface{}{
				"org_id":             "default", // Default multi-tenant scoping placeholder
				"type":               entity.EntityType,
				"canonical_name":     canonicalName,
				"id":                 stableID,
				"name":               entity.Name,
				"description":        entity.Description,
				"confidence":         entity.ConfidenceScore,
				"status":             string(graph.StatusActive),
				"processing_version": version.PromptVersion,
			})
			if err != nil {
				return nil, err
			}

			// 2. Merge SUPPORTED_BY relationship back to the Document
			_, err = tx.Run(ctx, r.builder.MergeEvidenceRelationship(), map[string]interface{}{
				"org_id":         "default",
				"type":           entity.EntityType,
				"canonical_name": canonicalName,
				"doc_id":         entity.DocID,
				"evidence_id":    entity.ID, // postgres raw entity ID
				"confidence":     entity.ConfidenceScore,
				"source_text":    entity.SourceText,
				"chunk_id":       entity.ChunkID,
				"run_id":         version.ProcessingRunID,
				"prompt_version": version.PromptVersion,
				"model_version":  version.ModelVersion,
			})
			if err != nil {
				return nil, err
			}

			// 3. Recalculate metrics dynamically based on evidence
			_, err = tx.Run(ctx, r.builder.RecalculateEntityMetrics(), map[string]interface{}{
				"id": stableID,
			})
			return nil, err
		})
		if err != nil {
			return fmt.Errorf("failed to sync graph node %s: %w", entity.Name, err)
		}
	}
	return nil
}

func (r *Neo4jRepository) SyncRelationships(ctx context.Context, version *graph.ProjectionVersion, rels []*entities.AIRelationship) error {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	for _, rel := range rels {
		_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
			// Look up canonical node IDs using the Postgres raw ID linkages to Neo4j SUPPORTED_BY edges
			res, err := tx.Run(ctx, `
				MATCH (from:Entity)-[:SUPPORTED_BY {id: $from_raw_id}]->(:Document)
				MATCH (to:Entity)-[:SUPPORTED_BY {id: $to_raw_id}]->(:Document)
				RETURN from.id as from_canonical_id, to.id as to_canonical_id
			`, map[string]interface{}{
				"from_raw_id": rel.FromEntityID,
				"to_raw_id":   rel.ToEntityID,
			})
			if err != nil {
				return nil, err
			}

			if !res.Next(ctx) {
				return nil, fmt.Errorf("could not resolve canonical nodes for raw relationship %s", rel.ID)
			}

			rec := res.Record()
			fromCanonicalID, _ := rec.Get("from_canonical_id")
			toCanonicalID, _ := rec.Get("to_canonical_id")

			// Calculate stable canonical rel ID to ensure idempotency
			relStableID := r.generateStableUUID(rel.DocID, rel.RelationType, fmt.Sprintf("%s:%s", fromCanonicalID, toCanonicalID))

			_, err = tx.Run(ctx, r.builder.MergeRelationship(rel.RelationType), map[string]interface{}{
				"from_id":    fromCanonicalID,
				"to_id":      toCanonicalID,
				"id":         relStableID,
				"raw_rel_id": rel.ID,
				"confidence": rel.ConfidenceScore,
				"doc_id":     rel.DocID,
				"status":     string(graph.StatusActive),
			})
			return nil, err
		})
		if err != nil {
			return fmt.Errorf("failed to sync graph relationship %s: %w", rel.RelationType, err)
		}
	}
	return nil
}

func (r *Neo4jRepository) GetNodes(ctx context.Context, filters map[string]interface{}, limit, offset int) ([]*graph.Entity, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (e:Entity)
		WHERE ($type IS NULL OR e.type = $type)
		RETURN e
		ORDER BY e.name
		SKIP $offset LIMIT $limit
	`
	var typeFilter interface{} = nil
	if t, ok := filters["type"].(string); ok && t != "" {
		typeFilter = t
	}

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{
			"type":   typeFilter,
			"limit":  limit,
			"offset": offset,
		})
		if err != nil {
			return nil, err
		}

		var list []*graph.Entity
		for result.Next(ctx) {
			rec := result.Record()
			rawNode, _ := rec.Get("e")
			node := rawNode.(neo4j.Node)
			domainEntity, err := r.mapper.ToDomainEntity(node)
			if err != nil {
				return nil, err
			}
			list = append(list, domainEntity)
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return res.([]*graph.Entity), nil
}

func (r *Neo4jRepository) GetEdges(ctx context.Context, limit, offset int) ([]*graph.Relationship, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (a:Entity)-[r]->(b:Entity)
		RETURN r, a.id as from_id, b.id as to_id
		SKIP $offset LIMIT $limit
	`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{
			"limit":  limit,
			"offset": offset,
		})
		if err != nil {
			return nil, err
		}

		var list []*graph.Relationship
		for result.Next(ctx) {
			rec := result.Record()
			rawRel, _ := rec.Get("r")
			fromID, _ := rec.Get("from_id")
			toID, _ := rec.Get("to_id")

			rel := rawRel.(neo4j.Relationship)
			domainRel, err := r.mapper.ToDomainRelationship(rel, fromID.(string), toID.(string))
			if err != nil {
				return nil, err
			}
			list = append(list, domainRel)
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return res.([]*graph.Relationship), nil
}

func (r *Neo4jRepository) GetNodeByID(ctx context.Context, id string) (*graph.Entity, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `MATCH (e:Entity {id: $id}) RETURN e`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{"id": id})
		if err != nil {
			return nil, err
		}
		if result.Next(ctx) {
			rawNode, _ := result.Record().Get("e")
			return r.mapper.ToDomainEntity(rawNode.(neo4j.Node))
		}
		return nil, fmt.Errorf("node not found")
	})
	if err != nil {
		return nil, err
	}
	return res.(*graph.Entity), nil
}

func (r *Neo4jRepository) GetNodeRelationships(ctx context.Context, id string) ([]*graph.Relationship, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (a:Entity {id: $id})-[r]->(b:Entity)
		RETURN r, a.id as from_id, b.id as to_id
		UNION
		MATCH (a:Entity)-[r]->(b:Entity {id: $id})
		RETURN r, a.id as from_id, b.id as to_id
	`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{"id": id})
		if err != nil {
			return nil, err
		}

		var list []*graph.Relationship
		for result.Next(ctx) {
			rec := result.Record()
			rawRel, _ := rec.Get("r")
			fromID, _ := rec.Get("from_id")
			toID, _ := rec.Get("to_id")

			rel := rawRel.(neo4j.Relationship)
			domainRel, err := r.mapper.ToDomainRelationship(rel, fromID.(string), toID.(string))
			if err != nil {
				return nil, err
			}
			list = append(list, domainRel)
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return res.([]*graph.Relationship), nil
}

func (r *Neo4jRepository) GetNodeEvidence(ctx context.Context, id string) ([]*graph.Evidence, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (e:Entity {id: $id})-[rel:SUPPORTED_BY]->(d:Document)
		RETURN rel, d
	`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{"id": id})
		if err != nil {
			return nil, err
		}

		var list []*graph.Evidence
		for result.Next(ctx) {
			rec := result.Record()
			rawRel, _ := rec.Get("rel")
			rawDoc, _ := rec.Get("d")

			rel := rawRel.(neo4j.Relationship)
			doc := rawDoc.(neo4j.Node)

			domainEvidence, err := r.mapper.ToDomainEvidence(rel, doc)
			if err != nil {
				return nil, err
			}
			list = append(list, domainEvidence)
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return res.([]*graph.Evidence), nil
}

func (r *Neo4jRepository) Search(ctx context.Context, query string, types []string, limit, offset int) ([]*graph.Entity, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (e:Entity)
		WHERE (toUpper(e.name) CONTAINS toUpper($query) OR toUpper(e.description) CONTAINS toUpper($query))
		  AND (size($types) = 0 OR e.type IN $types)
		RETURN e
		ORDER BY e.name
		SKIP $offset LIMIT $limit
	`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{
			"query":  query,
			"types":  types,
			"limit":  limit,
			"offset": offset,
		})
		if err != nil {
			return nil, err
		}

		var list []*graph.Entity
		for result.Next(ctx) {
			rec := result.Record()
			rawNode, _ := rec.Get("e")
			domainEntity, err := r.mapper.ToDomainEntity(rawNode.(neo4j.Node))
			if err != nil {
				return nil, err
			}
			list = append(list, domainEntity)
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return res.([]*graph.Entity), nil
}

func (r *Neo4jRepository) GetStatistics(ctx context.Context) (*graph.Statistics, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	stats := &graph.Statistics{}

	_, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		// Total entities
		res, err := tx.Run(ctx, "MATCH (e:Entity) RETURN count(e) as count", nil)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("count")
			if i, ok := val.(int64); ok {
				stats.TotalEntities = i
			}
		}

		// Total relationships
		res, err = tx.Run(ctx, "MATCH ()-[r]->() WHERE type(r) <> 'SUPPORTED_BY' RETURN count(r) as count", nil)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("count")
			if i, ok := val.(int64); ok {
				stats.TotalRelationships = i
			}
		}

		// Average node degree
		res, err = tx.Run(ctx, `
			MATCH (e:Entity)
			OPTIONAL MATCH (e)-[r]-() WHERE type(r) <> 'SUPPORTED_BY'
			WITH e, count(r) as degree
			RETURN avg(degree) as avg_degree
		`, nil)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("avg_degree")
			if f, ok := val.(float64); ok {
				stats.AverageNodeDegree = f
			}
		}

		// Graph density
		if stats.TotalEntities > 1 {
			possibleEdges := float64(stats.TotalEntities * (stats.TotalEntities - 1))
			stats.GraphDensity = float64(stats.TotalRelationships) / possibleEdges
		}

		// Documents processed count
		res, err = tx.Run(ctx, "MATCH (d:Document) RETURN count(d) as count", nil)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("count")
			if i, ok := val.(int64); ok {
				stats.DocumentsProcessed = i
			}
		}

		// Largest entity type
		res, err = tx.Run(ctx, `
			MATCH (e:Entity)
			RETURN e.type as type, count(e) as count
			ORDER BY count DESC LIMIT 1
		`, nil)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("type")
			if s, ok := val.(string); ok {
				stats.LargestEntityType = s
			}
		}

		// Largest relationship type
		res, err = tx.Run(ctx, `
			MATCH ()-[r]->() WHERE type(r) <> 'SUPPORTED_BY'
			RETURN type(r) as type, count(r) as count
			ORDER BY count DESC LIMIT 1
		`, nil)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("type")
			if s, ok := val.(string); ok {
				stats.LargestRelationshipType = s
			}
		}

		// Average evidence per entity
		res, err = tx.Run(ctx, `
			MATCH (e:Entity)
			OPTIONAL MATCH (e)-[r:SUPPORTED_BY]->()
			WITH e, count(r) as ev_count
			RETURN avg(ev_count) as avg_ev
		`, nil)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("avg_ev")
			if f, ok := val.(float64); ok {
				stats.AverageEvidencePerNode = f
			}
		}

		return nil, nil
	})

	return stats, err
}

func (r *Neo4jRepository) GetSubgraph(ctx context.Context, rootID string, depth int) ([]*graph.Entity, []*graph.Relationship, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	// Fetch path matching root ID and depth
	cypherQuery := `
		MATCH p = (root:Entity {id: $rootID})-[r*0..2]-(other:Entity)
		UNWIND nodes(p) as n
		UNWIND relationships(p) as rel
		RETURN collect(distinct n) as nodes, collect(distinct rel) as relationships
	`
	if depth > 3 {
		depth = 3 // prevent massive graph loads
	}

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{
			"rootID": rootID,
			"depth":  depth,
		})
		if err != nil {
			return nil, err
		}

		var entities []*graph.Entity
		var relationships []*graph.Relationship

		if result.Next(ctx) {
			rec := result.Record()
			rawNodes, _ := rec.Get("nodes")
			rawRels, _ := rec.Get("relationships")

			// Map nodes
			nodeMap := make(map[string]bool)
			for _, n := range rawNodes.([]interface{}) {
				node := n.(neo4j.Node)
				domainNode, err := r.mapper.ToDomainEntity(node)
				if err == nil && !nodeMap[domainNode.ID] {
					entities = append(entities, domainNode)
					nodeMap[domainNode.ID] = true
				}
			}

			// Map relationships
			relMap := make(map[string]bool)
			for _, rInterface := range rawRels.([]interface{}) {
				rel := rInterface.(neo4j.Relationship)
				relID, _ := rel.GetProperties()["id"].(string)

				if relID != "" && !relMap[relID] {
					// We need nodes connected to query start/end canonical IDs.
					// Since COLLECT returns relationship objects, we can run a quick lookup or retrieve the node elements from Neo4j elements directly.
					// A simpler approach in Cypher to get from/to IDs is to return paths or query them.
					// Let's resolve the start/end canonical IDs from the relationship
					domainRel, err := r.mapper.ToDomainRelationship(rel, "", "") // mapper will map properties, but let's query node linkages explicitly
					if err == nil {
						relationships = append(relationships, domainRel)
						relMap[relID] = true
					}
				}
			}
		}

		// Fix relationship from/to canonical IDs by querying they are connected to
		for _, rel := range relationships {
			// Find start/end node id in Neo4j
			resLink, err := tx.Run(ctx, `
				MATCH (a:Entity)-[r {id: $id}]->(b:Entity)
				RETURN a.id as from_id, b.id as to_id
			`, map[string]interface{}{"id": rel.ID})
			if err == nil && resLink.Next(ctx) {
				recLink := resLink.Record()
				fromID, _ := recLink.Get("from_id")
				toID, _ := recLink.Get("to_id")
				rel.FromEntityID = fromID.(string)
				rel.ToEntityID = toID.(string)
			}
		}

		return []interface{}{entities, relationships}, nil
	})
	if err != nil {
		return nil, nil, err
	}

	tuple := res.([]interface{})
	return tuple[0].([]*graph.Entity), tuple[1].([]*graph.Relationship), nil
}

func (r *Neo4jRepository) generateStableUUID(orgID, entityType, canonicalName string) string {
	hasher := md5.New()
	hasher.Write([]byte(orgID + ":" + entityType + ":" + canonicalName))
	hash := hasher.Sum(nil)
	return fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		hash[0], hash[1], hash[2], hash[3],
		hash[4], hash[5],
		hash[6]&0x0f|0x30, // version 3 UUID spec compatibility
		hash[7]&0x3f|0x80, // RFC 4122 variant
		hash[8], hash[9],
		hash[10], hash[11], hash[12], hash[13], hash[14], hash[15])
}
