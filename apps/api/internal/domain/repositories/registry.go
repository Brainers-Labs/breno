package repositories

type Registry struct {
	OrgRepo    OrganizationRepository
	DocRepo    DocumentRepository
	EvRepo     EvidenceRepository
	JobRepo    ProcessingJobRepository
	GraphRepo  KnowledgeGraphRepository
	CacheRepo  CacheRepository
	ConfigRepo ConfigurationRepository
}
