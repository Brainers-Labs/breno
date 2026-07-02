package cypher

const (
	CreateNode = `
		CREATE (n:%s)
		SET n += $props
		RETURN elementId(n) as id;
	`

	CreateRelationship = `
		MATCH (a) WHERE elementId(a) = $fromID
		MATCH (b) WHERE elementId(b) = $toID
		CREATE (a)-[r:%s]->(b)
		SET r += $props
		RETURN r;
	`

	DeleteNode = `
		MATCH (n) WHERE elementId(n) = $id
		DETACH DELETE n;
	`
)
