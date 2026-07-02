package repositories

type Registry struct {
	OrgRepo    OrganizationRepository
	DocRepo    DocumentRepository
	EvRepo     EvidenceRepository
	GraphRepo  KnowledgeGraphRepository
	CacheRepo  CacheRepository
	ConfigRepo ConfigurationRepository
}
