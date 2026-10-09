package graph

import (
	"context"
	"os"
	"testing"

	dbNeo4j "company-brain/api/internal/infrastructure/database/neo4j"
	"github.com/google/uuid"
	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

func TestPurgeDocument_Unconfigured(t *testing.T) {
	if err := (&Neo4jRepository{}).PurgeDocument(context.Background(), "x"); err == nil {
		t.Fatal("purge without a driver must report the graph as unavailable")
	}
}

func TestPurgeOrganization_Unconfigured(t *testing.T) {
	if _, err := (&Neo4jRepository{}).PurgeOrganization(context.Background(), uuid.New()); err == nil {
		t.Fatal("a workspace purge without a driver must report the graph as unavailable")
	}
}

// TestPurgeDocument_Live runs against a real Neo4j (TEST_NEO4J_URI,
// TEST_NEO4J_USER, TEST_NEO4J_PASSWORD): the purged document's node goes,
// an entity only it supported goes, a shared entity and an edge another
// document still supports stay (without the purged id).
func TestPurgeDocument_Live(t *testing.T) {
	uri := os.Getenv("TEST_NEO4J_URI")
	if uri == "" {
		t.Skip("TEST_NEO4J_URI not set")
	}
	ctx := context.Background()
	driver, err := neo4j.NewDriverWithContext(uri, neo4j.BasicAuth(os.Getenv("TEST_NEO4J_USER"), os.Getenv("TEST_NEO4J_PASSWORD"), ""))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = driver.Close(ctx) })
	org := "purge-test-" + uuid.NewString()
	d, d2 := uuid.NewString(), uuid.NewString()
	run := func(q string, p map[string]any) []*neo4j.Record {
		t.Helper()
		res, err := neo4j.ExecuteQuery(ctx, driver, q, p, neo4j.EagerResultTransformer)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return res.Records
	}
	t.Cleanup(func() { run(`MATCH (n) WHERE n.org_id = $org DETACH DELETE n`, map[string]any{"org": org}) })
	run(`CREATE (d:Document {id: $d, org_id: $org}), (d2:Document {id: $d2, org_id: $org}),
		(only:Entity {id: $org + '-only', org_id: $org}), (shared:Entity {id: $org + '-shared', org_id: $org}), (other:Entity {id: $org + '-other', org_id: $org}),
		(only)-[:SUPPORTED_BY {id: 'm1'}]->(d), (shared)-[:SUPPORTED_BY {id: 'm2'}]->(d), (shared)-[:SUPPORTED_BY {id: 'm3'}]->(d2),
		(other)-[:SUPPORTED_BY {id: 'm4'}]->(d2),
		(shared)-[:RELATES {doc_ids: [$d], doc_count: 1}]->(other),
		(other)-[:FUNDS {doc_ids: [$d, $d2], doc_count: 2}]->(shared)`,
		map[string]any{"d": d, "d2": d2, "org": org})

	repo := &Neo4jRepository{client: &dbNeo4j.Client{Driver: driver}}
	if err := repo.PurgeDocument(ctx, d); err != nil {
		t.Fatal(err)
	}
	count := func(q string) int64 {
		recs := run(q, map[string]any{"org": org, "d": d})
		n, _ := recs[0].Values[0].(int64)
		return n
	}
	if n := count(`MATCH (x:Document {id: $d}) RETURN count(x)`); n != 0 {
		t.Errorf("document node remains")
	}
	if n := count(`MATCH (x:Entity {id: $org + '-only'}) RETURN count(x)`); n != 0 {
		t.Errorf("entity supported only by the purged document remains")
	}
	if n := count(`MATCH (x:Entity) WHERE x.id IN [$org + '-shared', $org + '-other'] RETURN count(x)`); n != 2 {
		t.Errorf("entities still supported elsewhere: %d, want 2", n)
	}
	if n := count(`MATCH (:Entity {org_id: $org})-[r:RELATES]->() RETURN count(r)`); n != 0 {
		t.Errorf("edge supported only by the purged document remains")
	}
	recs := run(`MATCH (:Entity {org_id: $org})-[r:FUNDS]->() RETURN r.doc_ids, r.doc_count`, map[string]any{"org": org})
	if len(recs) != 1 {
		t.Fatalf("shared edge: %d", len(recs))
	}
	ids, _ := recs[0].Values[0].([]any)
	if len(ids) != 1 || ids[0] != d2 || recs[0].Values[1] != int64(1) {
		t.Errorf("shared edge doc_ids = %v count %v", ids, recs[0].Values[1])
	}
	if n := count(`MATCH (x:Entity {org_id: $org}) WHERE x.purge_candidate IS NOT NULL RETURN count(x)`); n != 0 {
		t.Errorf("purge markers left behind")
	}
}

// TestPurgeOrganization_Live is the workspace-scoped counterpart, against a
// real Neo4j (TEST_NEO4J_URI, TEST_NEO4J_USER, TEST_NEO4J_PASSWORD): every
// node carrying the workspace's org_id goes with its edges, the count comes
// back, and a second workspace in the same graph is untouched — the purge is
// one tenant's, not the database's.
func TestPurgeOrganization_Live(t *testing.T) {
	uri := os.Getenv("TEST_NEO4J_URI")
	if uri == "" {
		t.Skip("TEST_NEO4J_URI not set")
	}
	ctx := context.Background()
	driver, err := neo4j.NewDriverWithContext(uri, neo4j.BasicAuth(os.Getenv("TEST_NEO4J_USER"), os.Getenv("TEST_NEO4J_PASSWORD"), ""))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = driver.Close(ctx) })

	orgUUID, otherUUID := uuid.New(), uuid.New()
	org, other := orgUUID.String(), otherUUID.String()
	run := func(q string, p map[string]any) []*neo4j.Record {
		t.Helper()
		res, err := neo4j.ExecuteQuery(ctx, driver, q, p, neo4j.EagerResultTransformer)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return res.Records
	}
	t.Cleanup(func() {
		run(`MATCH (n) WHERE n.org_id IN [$a, $b] DETACH DELETE n`, map[string]any{"a": org, "b": other})
	})

	// Three nodes for the workspace being erased — one of them linked to a
	// node of the other workspace, so the delete has an edge to cross.
	run(`CREATE (d:Document {id: $org + '-doc', org_id: $org}),
		(e:Entity {id: $org + '-ent', org_id: $org}),
		(o:Entity {id: $org + '-other', org_id: $org}),
		(k:Entity {id: $other + '-ent', org_id: $other}),
		(e)-[:SUPPORTED_BY {id: 'm1'}]->(d), (e)-[:RELATES {doc_ids: [], doc_count: 0}]->(o),
		(k)-[:RELATES {doc_ids: [], doc_count: 0}]->(e)`,
		map[string]any{"org": org, "other": other})

	repo := &Neo4jRepository{client: &dbNeo4j.Client{Driver: driver}}
	before := run(`MATCH (n) WHERE n.org_id = $org RETURN count(n)`, map[string]any{"org": org})
	want, _ := before[0].Values[0].(int64)
	if want == 0 {
		t.Fatal("the fixture did not create any nodes for the workspace")
	}
	deleted, err := repo.PurgeOrganization(ctx, orgUUID)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != want {
		t.Errorf("deleted = %d, want %d", deleted, want)
	}
	count := func(q string, p map[string]any) int64 {
		recs := run(q, p)
		n, _ := recs[0].Values[0].(int64)
		return n
	}
	if n := count(`MATCH (n) WHERE n.org_id = $org RETURN count(n)`, map[string]any{"org": org}); n != 0 {
		t.Errorf("%d nodes remain for the erased workspace", n)
	}
	if n := count(`MATCH (n) WHERE n.org_id = $other RETURN count(n)`, map[string]any{"other": other}); n != 1 {
		t.Errorf("the other workspace has %d nodes, want its 1 untouched", n)
	}
	// The cross-workspace edge went with its endpoint rather than dangling.
	if n := count(`MATCH ()-[r:RELATES]->(e {id: $org + '-ent'}) RETURN count(r)`, map[string]any{"org": org}); n != 0 {
		t.Errorf("%d edges pointing at the erased workspace remain", n)
	}
}
