package graph

import (
	"context"
	"crypto/md5" // #nosec G501 -- deterministic UUID derivation, not a security primitive
	"encoding/json"
	"fmt"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/graph"
	dbNeo4j "company-brain/api/internal/infrastructure/database/neo4j"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

// errNoTenant is returned by graph reads when the request context carries no
// authenticated organization — the explorer fails closed rather than serving
// another tenant's graph.
var errNoTenant = fmt.Errorf("graph: no authenticated tenant in request context")

// orgScope extracts the caller's organization from the request context. All
// explorer read queries funnel through this so a future query cannot forget
// to scope: no org, no results.
func orgScope(ctx context.Context) (string, error) {
	reqCtx := types.FromContext(ctx)
	if reqCtx == nil || reqCtx.Identity == nil ||
		reqCtx.Identity.OrganizationID == uuid.Nil {
		return "", errNoTenant
	}
	return reqCtx.Identity.OrganizationID.String(), nil
}

type Neo4jRepository struct {
	client        *dbNeo4j.Client
	pgPool        *pgxpool.Pool
	builder       *CypherBuilder
	mapper        *Mapper
	canonicalizer graph.CanonicalizationService
}

func NewNeo4jRepository(client *dbNeo4j.Client, pgPool *pgxpool.Pool, canonicalizer graph.CanonicalizationService) graph.Repository {
	repo := &Neo4jRepository{
		client:        client,
		pgPool:        pgPool,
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

// resolveDocOrg looks up a document's org_id so graph nodes carry the real
// tenant scope instead of a placeholder. Results are cached per sync batch.
func (r *Neo4jRepository) resolveDocOrg(ctx context.Context, cache map[string]string, docID string) (string, error) {
	if orgID, ok := cache[docID]; ok {
		return orgID, nil
	}
	var orgID string
	err := r.pgPool.QueryRow(ctx, `SELECT org_id FROM documents WHERE id = $1`, docID).Scan(&orgID)
	if err != nil {
		return "", fmt.Errorf("resolve org for document %s: %w", docID, err)
	}
	cache[docID] = orgID
	return orgID, nil
}

func (r *Neo4jRepository) SyncEntities(ctx context.Context, version *graph.ProjectionVersion, entities []*entities.AIEntity) error {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	orgCache := make(map[string]string)
	for _, entity := range entities {
		canonicalName := r.canonicalizer.Canonicalize(entity.Name)
		orgID, err := r.resolveDocOrg(ctx, orgCache, entity.DocID)
		if err != nil {
			return err
		}
		stableID := r.generateStableUUID(orgID, entity.EntityType, canonicalName)

		_, err = session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
			// 1. Merge Entity node
			_, err := tx.Run(ctx, r.builder.MergeEntityNode(), map[string]interface{}{
				"org_id":             orgID,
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
				"org_id":         orgID,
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
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (e:Entity)
		WHERE e.org_id = $org_id AND ($type IS NULL OR e.type = $type)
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
			"org_id": orgID,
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
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (a:Entity)-[r]->(b:Entity)
		WHERE a.org_id = $org_id AND b.org_id = $org_id
		RETURN r, a.id as from_id, b.id as to_id
		SKIP $offset LIMIT $limit
	`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{
			"org_id": orgID,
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
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `MATCH (e:Entity {id: $id}) WHERE e.org_id = $org_id RETURN e`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{"id": id, "org_id": orgID})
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
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (a:Entity {id: $id})-[r]->(b:Entity)
		WHERE a.org_id = $org_id AND b.org_id = $org_id
		RETURN r, a.id as from_id, b.id as to_id
		UNION
		MATCH (a:Entity)-[r]->(b:Entity {id: $id})
		WHERE a.org_id = $org_id AND b.org_id = $org_id
		RETURN r, a.id as from_id, b.id as to_id
	`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{"id": id, "org_id": orgID})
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
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (e:Entity {id: $id})-[rel:SUPPORTED_BY]->(d:Document)
		WHERE e.org_id = $org_id
		RETURN rel, d
	`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{"id": id, "org_id": orgID})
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

// GetDocumentEntities is GetNodeEvidence run in reverse: given a document, the
// entities it supports. Documents aren't :Entity nodes (see SyncDocument), so
// GetSubgraph can't root on one directly — this is the personal edition's
// Connections/Graph tabs' actual entry point into the graph.
func (r *Neo4jRepository) GetDocumentEntities(ctx context.Context, docID string) ([]*graph.Entity, error) {
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (d:Document {id: $id})<-[:SUPPORTED_BY]-(e:Entity)
		WHERE d.org_id = $org_id
		RETURN DISTINCT e
	`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{"id": docID, "org_id": orgID})
		if err != nil {
			return nil, err
		}

		var list []*graph.Entity
		for result.Next(ctx) {
			rawNode, _ := result.Record().Get("e")
			domainNode, err := r.mapper.ToDomainEntity(rawNode.(neo4j.Node))
			if err != nil {
				return nil, err
			}
			list = append(list, domainNode)
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return res.([]*graph.Entity), nil
}

func (r *Neo4jRepository) Search(ctx context.Context, query string, types []string, limit, offset int) ([]*graph.Entity, error) {
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypherQuery := `
		MATCH (e:Entity)
		WHERE e.org_id = $org_id
		  AND (toUpper(e.name) CONTAINS toUpper($query) OR toUpper(e.description) CONTAINS toUpper($query))
		  AND (size($types) = 0 OR e.type IN $types)
		RETURN e
		ORDER BY e.name
		SKIP $offset LIMIT $limit
	`

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, map[string]interface{}{
			"org_id": orgID,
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
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	stats := &graph.Statistics{}
	p := map[string]interface{}{"org_id": orgID}

	_, err = session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		// Total entities
		res, err := tx.Run(ctx, "MATCH (e:Entity) WHERE e.org_id = $org_id RETURN count(e) as count", p)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("count")
			if i, ok := val.(int64); ok {
				stats.TotalEntities = i
			}
		}

		// Total relationships
		res, err = tx.Run(ctx, "MATCH (a:Entity)-[r]->(b:Entity) WHERE a.org_id = $org_id AND b.org_id = $org_id AND type(r) <> 'SUPPORTED_BY' RETURN count(r) as count", p)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("count")
			if i, ok := val.(int64); ok {
				stats.TotalRelationships = i
			}
		}

		// Average node degree
		res, err = tx.Run(ctx, `
			MATCH (e:Entity) WHERE e.org_id = $org_id
			OPTIONAL MATCH (e)-[r]-() WHERE type(r) <> 'SUPPORTED_BY'
			WITH e, count(r) as degree
			RETURN avg(degree) as avg_degree
		`, p)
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
		res, err = tx.Run(ctx, "MATCH (d:Document) WHERE d.org_id = $org_id RETURN count(d) as count", p)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("count")
			if i, ok := val.(int64); ok {
				stats.DocumentsProcessed = i
			}
		}

		// Largest entity type
		res, err = tx.Run(ctx, `
			MATCH (e:Entity) WHERE e.org_id = $org_id
			RETURN e.type as type, count(e) as count
			ORDER BY count DESC LIMIT 1
		`, p)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("type")
			if s, ok := val.(string); ok {
				stats.LargestEntityType = s
			}
		}

		// Largest relationship type
		res, err = tx.Run(ctx, `
			MATCH (a:Entity)-[r]->(b:Entity) WHERE a.org_id = $org_id AND b.org_id = $org_id AND type(r) <> 'SUPPORTED_BY'
			RETURN type(r) as type, count(r) as count
			ORDER BY count DESC LIMIT 1
		`, p)
		if err == nil && res.Next(ctx) {
			val, _ := res.Record().Get("type")
			if s, ok := val.(string); ok {
				stats.LargestRelationshipType = s
			}
		}

		// Average evidence per entity
		res, err = tx.Run(ctx, `
			MATCH (e:Entity) WHERE e.org_id = $org_id
			OPTIONAL MATCH (e)-[r:SUPPORTED_BY]->()
			WITH e, count(r) as ev_count
			RETURN avg(ev_count) as avg_ev
		`, p)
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

// freshnessWindowDays bounds how recently an entity must have been updated to
// count as "fresh" for the graph health score.
const freshnessWindowDays = 90

func (r *Neo4jRepository) GetKnowledgeFreshness(ctx context.Context) (float64, error) {
	orgID, err := orgScope(ctx)
	if err != nil {
		return 0, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		// Fraction of entities whose updated_at falls within the freshness
		// window. Entities missing updated_at are treated as stale (excluded
		// from the recent count). An org with no entities returns 0.
		result, runErr := tx.Run(ctx, `
			MATCH (e:Entity) WHERE e.org_id = $org_id
			WITH count(e) AS total,
			     count(CASE WHEN e.updated_at >= datetime() - duration({days: $window}) THEN 1 END) AS recent
			RETURN CASE WHEN total = 0 THEN 0.0 ELSE toFloat(recent) / total END AS freshness
		`, map[string]interface{}{"org_id": orgID, "window": freshnessWindowDays})
		if runErr != nil {
			return 0.0, runErr
		}
		if result.Next(ctx) {
			if val, ok := result.Record().Get("freshness"); ok {
				if f, ok := val.(float64); ok {
					return f, nil
				}
			}
		}
		return 0.0, nil
	})
	if err != nil {
		return 0, err
	}
	return res.(float64), nil
}

func (r *Neo4jRepository) GetEntityTypeDistribution(ctx context.Context) ([]graph.EntityTypeCount, error) {
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, runErr := tx.Run(ctx, `
			MATCH (e:Entity) WHERE e.org_id = $org_id
			RETURN coalesce(e.type, 'unknown') AS type, count(e) AS count
			ORDER BY count DESC
		`, map[string]interface{}{"org_id": orgID})
		if runErr != nil {
			return nil, runErr
		}
		var counts []graph.EntityTypeCount
		for result.Next(ctx) {
			rec := result.Record()
			typeVal, _ := rec.Get("type")
			countVal, _ := rec.Get("count")
			t, _ := typeVal.(string)
			c, _ := countVal.(int64)
			if t == "" {
				t = "unknown"
			}
			counts = append(counts, graph.EntityTypeCount{Type: t, Count: c})
		}
		return counts, nil
	})
	if err != nil {
		return nil, err
	}
	return res.([]graph.EntityTypeCount), nil
}

func (r *Neo4jRepository) GetSubgraph(ctx context.Context, rootID string, depth int) ([]*graph.Entity, []*graph.Relationship, error) {
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	// Fetch path matching root ID and depth, scoped so traversal cannot
	// cross into another tenant's subgraph.
	cypherQuery := `
		MATCH p = (root:Entity {id: $rootID})-[r*0..2]-(other:Entity)
		WHERE root.org_id = $org_id AND all(x IN nodes(p) WHERE x.org_id = $org_id)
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
			"org_id": orgID,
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
	hasher := md5.New() // #nosec G401 -- deterministic UUID derivation, not a security primitive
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

// ─── G7 Organizational Digital Twin ──────────────────────────────────────────

func (r *Neo4jRepository) GetNodePath(ctx context.Context, fromID, toID string) ([]*graph.Entity, []*graph.Relationship, error) {
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, errRun := tx.Run(ctx, `
			MATCH p = shortestPath((a:Entity {id: $fromID})-[*..10]-(b:Entity {id: $toID}))
			WHERE a.org_id = $org_id AND b.org_id = $org_id AND all(x IN nodes(p) WHERE x.org_id = $org_id)
			RETURN nodes(p) as nodes, relationships(p) as rels
		`, map[string]interface{}{"fromID": fromID, "toID": toID, "org_id": orgID})
		if errRun != nil {
			return nil, errRun
		}

		var entities []*graph.Entity
		var relationships []*graph.Relationship
		nodeMap := make(map[string]bool)
		relMap := make(map[string]bool)

		if result.Next(ctx) {
			record := result.Record()
			nodesVal, _ := record.Get("nodes")
			relsVal, _ := record.Get("rels")

			if nodesList, ok := nodesVal.([]interface{}); ok {
				for _, nVal := range nodesList {
					if node, okNode := nVal.(neo4j.Node); okNode {
						domainNode, errMap := r.mapper.ToDomainEntity(node)
						if errMap == nil && !nodeMap[domainNode.ID] {
							entities = append(entities, domainNode)
							nodeMap[domainNode.ID] = true
						}
					}
				}
			}

			if relsList, ok := relsVal.([]interface{}); ok {
				for _, rVal := range relsList {
					if rel, okRel := rVal.(neo4j.Relationship); okRel {
						domainRel, errMap := r.mapper.ToDomainRelationship(rel, "", "")
						if errMap == nil && !relMap[domainRel.ID] {
							relationships = append(relationships, domainRel)
							relMap[domainRel.ID] = true
						}
					}
				}
			}
		}

		// Hydrate relationship targets
		for _, rel := range relationships {
			resLink, errLink := tx.Run(ctx, `
				MATCH (a:Entity)-[r {id: $id}]->(b:Entity)
				RETURN a.id as from_id, b.id as to_id
			`, map[string]interface{}{"id": rel.ID})
			if errLink == nil && resLink.Next(ctx) {
				recLink := resLink.Record()
				from, _ := recLink.Get("from_id")
				to, _ := recLink.Get("to_id")
				rel.FromEntityID = from.(string)
				rel.ToEntityID = to.(string)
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

func (r *Neo4jRepository) GetTemporalTimeline(ctx context.Context, id string) ([]*graph.Entity, error) {
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, errRun := tx.Run(ctx, `
			MATCH (e:Entity {id: $id})<-[:VERSION_OF*0..]-(v:Entity)
			WHERE e.org_id = $org_id AND v.org_id = $org_id
			RETURN v ORDER BY v.created_at DESC
		`, map[string]interface{}{"id": id, "org_id": orgID})
		if errRun != nil {
			return nil, errRun
		}

		var list []*graph.Entity
		for result.Next(ctx) {
			record := result.Record()
			vNode, _ := record.Get("v")
			if node, okNode := vNode.(neo4j.Node); okNode {
				domainNode, errMap := r.mapper.ToDomainEntity(node)
				if errMap == nil {
					list = append(list, domainNode)
				}
			}
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return res.([]*graph.Entity), nil
}

func (r *Neo4jRepository) GetGraphDiff(ctx context.Context, orgID string, from, to time.Time) (*graph.GraphDiff, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		// New nodes in time window
		resNewNodes, errRun := tx.Run(ctx, `
			MATCH (e:Entity)
			WHERE e.org_id = $orgID AND e.created_at >= $fromTime AND e.created_at <= $toTime
			RETURN e
		`, map[string]interface{}{"orgID": orgID, "fromTime": from.Format(time.RFC3339), "toTime": to.Format(time.RFC3339)})
		if errRun != nil {
			return nil, errRun
		}

		var newNodes []*graph.Entity
		for resNewNodes.Next(ctx) {
			nodeVal, _ := resNewNodes.Record().Get("e")
			if node, okNode := nodeVal.(neo4j.Node); okNode {
				domainNode, errMap := r.mapper.ToDomainEntity(node)
				if errMap == nil {
					newNodes = append(newNodes, domainNode)
				}
			}
		}

		// New relationships in time window
		resNewRels, errRun2 := tx.Run(ctx, `
			MATCH (a:Entity)-[rel]->(b:Entity)
			WHERE a.org_id = $orgID AND rel.created_at >= $fromTime AND rel.created_at <= $toTime
			RETURN rel, a.id as from_id, b.id as to_id
		`, map[string]interface{}{"orgID": orgID, "fromTime": from.Format(time.RFC3339), "toTime": to.Format(time.RFC3339)})
		if errRun2 != nil {
			return nil, errRun2
		}

		var newEdges []*graph.Relationship
		for resNewRels.Next(ctx) {
			rec := resNewRels.Record()
			relVal, _ := rec.Get("rel")
			fromID, _ := rec.Get("from_id")
			toID, _ := rec.Get("to_id")
			if rel, okRel := relVal.(neo4j.Relationship); okRel {
				domainRel, errMap := r.mapper.ToDomainRelationship(rel, fromID.(string), toID.(string))
				if errMap == nil {
					newEdges = append(newEdges, domainRel)
				}
			}
		}

		return &graph.GraphDiff{
			FromTime: from,
			ToTime:   to,
			NewNodes: newNodes,
			NewEdges: newEdges,
		}, nil
	})
	if err != nil {
		return nil, err
	}
	return res.(*graph.GraphDiff), nil
}

func (r *Neo4jRepository) GetBlastRadius(ctx context.Context, id string) (*graph.BlastRadius, error) {
	orgID, err := orgScope(ctx)
	if err != nil {
		return nil, err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		// Run BFS query up to depth 3
		result, errRun := tx.Run(ctx, `
			MATCH (e:Entity {id: $id})
			WHERE e.org_id = $org_id
			MATCH p = (e)-[*1..3]->(affected:Entity)
			WHERE all(x IN nodes(p) WHERE x.org_id = $org_id)
			RETURN affected, length(p) as depth
		`, map[string]interface{}{"id": id, "org_id": orgID})
		if errRun != nil {
			return nil, errRun
		}

		var affectedEmployees []string
		var affectedProcesses []string
		var affectedPolicies []string
		var affectedDecisions []string
		var affectedCustomers []string
		directCount := 0
		indirectCount := 0

		seen := make(map[string]bool)

		for result.Next(ctx) {
			rec := result.Record()
			nodeVal, _ := rec.Get("affected")
			depthVal, _ := rec.Get("depth")
			depth := int(depthVal.(int64))

			if node, okNode := nodeVal.(neo4j.Node); okNode {
				domainNode, errMap := r.mapper.ToDomainEntity(node)
				if errMap == nil {
					if seen[domainNode.ID] {
						continue
					}
					seen[domainNode.ID] = true

					if depth == 1 {
						directCount++
					} else {
						indirectCount++
					}

					switch domainNode.Type {
					case "Employee":
						affectedEmployees = append(affectedEmployees, domainNode.Name)
					case "Process":
						affectedProcesses = append(affectedProcesses, domainNode.Name)
					case "Policy":
						affectedPolicies = append(affectedPolicies, domainNode.Name)
					case "Decision":
						affectedDecisions = append(affectedDecisions, domainNode.Name)
					case "Customer":
						affectedCustomers = append(affectedCustomers, domainNode.Name)
					}
				}
			}
		}

		return &graph.BlastRadius{
			NodeID:            id,
			DirectImpactCount: directCount,
			IndirectImpact:    indirectCount,
			EstimatedCost:     float64(directCount)*50.0 + float64(indirectCount)*10.0,
			AffectedEmployees: affectedEmployees,
			AffectedProcesses: affectedProcesses,
			AffectedPolicies:  affectedPolicies,
			AffectedDecisions: affectedDecisions,
			AffectedCustomers: affectedCustomers,
		}, nil
	})
	if err != nil {
		return nil, err
	}
	return res.(*graph.BlastRadius), nil
}

func (r *Neo4jRepository) QuerySemanticGraph(ctx context.Context, query string) (string, error) {
	orgID, err := orgScope(ctx)
	if err != nil {
		return "", err
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	cypher := `MATCH (n:Entity) WHERE n.org_id = $org_id RETURN n LIMIT 10`
	if len(query) > 0 {
		cypher = `
			MATCH (n:Entity)
			WHERE n.org_id = $org_id AND (toLower(n.name) CONTAINS toLower($q) OR toLower(n.description) CONTAINS toLower($q))
			RETURN n LIMIT 10
		`
	}

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, errRun := tx.Run(ctx, cypher, map[string]interface{}{"q": query, "org_id": orgID})
		if errRun != nil {
			return nil, errRun
		}

		var list []map[string]interface{}
		for result.Next(ctx) {
			rec := result.Record()
			nodeVal, _ := rec.Get("n")
			if node, okNode := nodeVal.(neo4j.Node); okNode {
				domainNode, errMap := r.mapper.ToDomainEntity(node)
				if errMap == nil {
					list = append(list, map[string]interface{}{
						"id":   domainNode.ID,
						"name": domainNode.Name,
						"type": domainNode.Type,
					})
				}
			}
		}
		bytesVal, _ := json.Marshal(list)
		return string(bytesVal), nil
	})
	if err != nil {
		return "", err
	}
	return res.(string), nil
}

// RunGraphAlgorithms exports the org's entity graph and computes real
// degree, PageRank, Brandes betweenness, and label-propagation communities
// in Go (see algorithms.go). This replaced two fabricated implementations:
// "centrality" used Neo4j-4 syntax that errors on 5.x, and "Louvain" was
// id(n) % 5. Neo4j GDS procedures are unavailable on community edition, so
// export-and-compute is the honest architecture at current graph sizes.
func (r *Neo4jRepository) RunGraphAlgorithms(ctx context.Context, orgID string) (map[string]*graph.NodeAlgorithmResult, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	type export struct {
		nodes []string
		edges []Edge
	}

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		ex := &export{}

		nodeRes, errRun := tx.Run(ctx, `
			MATCH (n:Entity)
			WHERE n.org_id = $org_id
			RETURN n.id AS id
		`, map[string]interface{}{"org_id": orgID})
		if errRun != nil {
			return nil, errRun
		}
		for nodeRes.Next(ctx) {
			if id, ok := nodeRes.Record().Get("id"); ok {
				if s, okStr := id.(string); okStr {
					ex.nodes = append(ex.nodes, s)
				}
			}
		}

		edgeRes, errRun := tx.Run(ctx, `
			MATCH (a:Entity)-[r]->(b:Entity)
			WHERE a.org_id = $org_id AND b.org_id = $org_id
			RETURN a.id AS src, b.id AS dst
		`, map[string]interface{}{"org_id": orgID})
		if errRun != nil {
			return nil, errRun
		}
		for edgeRes.Next(ctx) {
			rec := edgeRes.Record()
			src, _ := rec.Get("src")
			dst, _ := rec.Get("dst")
			s, okS := src.(string)
			d, okD := dst.(string)
			if okS && okD {
				ex.edges = append(ex.edges, Edge{Src: s, Dst: d})
			}
		}
		return ex, nil
	})
	if err != nil {
		return nil, err
	}

	ex := res.(*export)
	return ComputeGraphAlgorithms(ex.nodes, ex.edges), nil
}

// ─── Metrics & Health Postgres Cache ────────────────────────────────────────

func (r *Neo4jRepository) SaveMetricsCache(ctx context.Context, metrics []*graph.NodeMetric) error {
	if r.pgPool == nil {
		return nil
	}
	for _, m := range metrics {
		_, err := r.pgPool.Exec(ctx, `
			INSERT INTO graph_metrics (org_id, node_id, pagerank, betweenness, community, degree, calculated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (org_id, node_id) DO UPDATE SET
				pagerank = EXCLUDED.pagerank,
				betweenness = EXCLUDED.betweenness,
				community = EXCLUDED.community,
				degree = EXCLUDED.degree,
				calculated_at = EXCLUDED.calculated_at`,
			m.OrgID, m.NodeID, m.PageRank, m.Betweenness, m.Community, m.Degree, m.CalculatedAt,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Neo4jRepository) GetMetricsCache(ctx context.Context, orgID string) ([]*graph.NodeMetric, error) {
	if r.pgPool == nil {
		return nil, nil
	}
	rows, err := r.pgPool.Query(ctx, `
		SELECT org_id, node_id, pagerank, betweenness, community, degree, calculated_at
		FROM graph_metrics
		WHERE org_id = $1`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*graph.NodeMetric
	for rows.Next() {
		var m graph.NodeMetric
		m.OrgID = uuid.MustParse(orgID)
		errScan := rows.Scan(&m.OrgID, &m.NodeID, &m.PageRank, &m.Betweenness, &m.Community, &m.Degree, &m.CalculatedAt)
		if errScan != nil {
			return nil, errScan
		}
		list = append(list, &m)
	}
	return list, nil
}

func (r *Neo4jRepository) SaveHealthScore(ctx context.Context, score *graph.GraphHealthScore) error {
	if r.pgPool == nil {
		return nil
	}
	_, err := r.pgPool.Exec(ctx, `
		INSERT INTO graph_health_scores (org_id, knowledge_density, doc_coverage, freshness, decision_confidence, compliance_rate, overall_score, calculated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		score.OrgID, score.KnowledgeDensity, score.DocCoverage, score.Freshness, score.DecisionConfidence, score.ComplianceRate, score.OverallScore, score.CalculatedAt,
	)
	return err
}

func (r *Neo4jRepository) GetLatestHealthScore(ctx context.Context, orgID string) (*graph.GraphHealthScore, error) {
	if r.pgPool == nil {
		return nil, nil
	}
	row := r.pgPool.QueryRow(ctx, `
		SELECT id, org_id, knowledge_density, doc_coverage, freshness, decision_confidence, compliance_rate, overall_score, calculated_at
		FROM graph_health_scores
		WHERE org_id = $1
		ORDER BY calculated_at DESC
		LIMIT 1`, orgID)
	var score graph.GraphHealthScore
	err := row.Scan(&score.ID, &score.OrgID, &score.KnowledgeDensity, &score.DocCoverage, &score.Freshness, &score.DecisionConfidence, &score.ComplianceRate, &score.OverallScore, &score.CalculatedAt)
	if err != nil {
		return nil, err
	}
	return &score, nil
}

func (r *Neo4jRepository) GetHealthScoreHistory(ctx context.Context, orgID string, limit int) ([]*graph.GraphHealthScore, error) {
	if r.pgPool == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 30
	}
	// Take the most recent `limit` rows, then return them oldest-first so the
	// trend chart reads left-to-right in time.
	rows, err := r.pgPool.Query(ctx, `
		SELECT id, org_id, knowledge_density, doc_coverage, freshness, decision_confidence, compliance_rate, overall_score, calculated_at
		FROM (
			SELECT id, org_id, knowledge_density, doc_coverage, freshness, decision_confidence, compliance_rate, overall_score, calculated_at
			FROM graph_health_scores
			WHERE org_id = $1
			ORDER BY calculated_at DESC
			LIMIT $2
		) recent
		ORDER BY calculated_at ASC`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []*graph.GraphHealthScore
	for rows.Next() {
		var s graph.GraphHealthScore
		if err := rows.Scan(&s.ID, &s.OrgID, &s.KnowledgeDensity, &s.DocCoverage, &s.Freshness, &s.DecisionConfidence, &s.ComplianceRate, &s.OverallScore, &s.CalculatedAt); err != nil {
			return nil, err
		}
		history = append(history, &s)
	}
	return history, rows.Err()
}

// errGraphUnavailable: no Neo4j driver is configured.
var errGraphUnavailable = fmt.Errorf("graph: neo4j is not configured")

// PurgeDocument removes a permanently deleted document's projection: the
// :Document node and its SUPPORTED_BY edges, the document's id from every
// entity-to-entity edge (edges supported by no remaining document go), and
// entities no remaining document supports (lifecycle.GraphPurger).
func (r *Neo4jRepository) PurgeDocument(ctx context.Context, docID string) error {
	if r == nil || r.client == nil || r.client.Driver == nil {
		return errGraphUnavailable
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)
	_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		steps := []string{
			// Entities this document supported — re-checked after it goes.
			`MATCH (e:Entity)-[:SUPPORTED_BY]->(d:Document {id: $id})
			 SET e.purge_candidate = true`,
			`MATCH (:Entity)-[r]->(:Entity) WHERE r.doc_ids IS NOT NULL AND $id IN r.doc_ids
			 SET r.doc_ids = [x IN r.doc_ids WHERE x <> $id], r.doc_count = size([x IN r.doc_ids WHERE x <> $id])`,
			`MATCH (:Entity)-[r]->(:Entity) WHERE r.doc_ids IS NOT NULL AND size(r.doc_ids) = 0
			 DELETE r`,
			`MATCH (d:Document {id: $id}) DETACH DELETE d`,
			`MATCH (e:Entity {purge_candidate: true})
			 WHERE NOT (e)-[:SUPPORTED_BY]->(:Document)
			 DETACH DELETE e`,
			`MATCH (e:Entity {purge_candidate: true}) REMOVE e.purge_candidate`,
		}
		for _, q := range steps {
			res, err := tx.Run(ctx, q, map[string]interface{}{"id": docID})
			if err != nil {
				return nil, err
			}
			if _, err := res.Consume(ctx); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	if err != nil {
		return fmt.Errorf("graph: purge document %s: %w", docID, err)
	}
	return nil
}

// PurgeOrganization removes everything a workspace projected into the graph
// and reports how many nodes went. Every node this repository writes carries
// the resolved org_id (documents via SyncDocument, entities and the evidence
// edges between them via SyncEntities), so one DETACH DELETE takes the nodes
// and the relationships together — no per-document walk, and no entity left
// behind because no surviving document happened to support it.
//
// It is deliberately the whole tenant: a workspace being erased must not leave
// a single node that names it.
func (r *Neo4jRepository) PurgeOrganization(ctx context.Context, orgID uuid.UUID) (int64, error) {
	if r == nil || r.client == nil || r.client.Driver == nil {
		return 0, errGraphUnavailable
	}
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)
	var deleted int64
	_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		res, err := tx.Run(ctx,
			`MATCH (n) WHERE n.org_id = $org_id DETACH DELETE n RETURN count(n) AS deleted`,
			map[string]interface{}{"org_id": orgID.String()})
		if err != nil {
			return nil, err
		}
		record, err := res.Single(ctx)
		if err != nil {
			return nil, err
		}
		n, _ := record.Get("deleted")
		if v, ok := n.(int64); ok {
			deleted = v
		}
		return nil, nil
	})
	if err != nil {
		return 0, fmt.Errorf("graph: purge organization %s: %w", orgID, err)
	}
	return deleted, nil
}
