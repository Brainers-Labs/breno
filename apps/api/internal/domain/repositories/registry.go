package repositories

import "company-brain/api/internal/domain/search"

type Registry struct {
	OrgRepo           OrganizationRepository
	DocRepo           DocumentRepository
	EvRepo            EvidenceRepository
	JobRepo           ProcessingJobRepository
	GraphRepo         KnowledgeGraphRepository
	CacheRepo         CacheRepository
	ConfigRepo        ConfigurationRepository
	AIEntityRepo      AIEntityRepository
	AIRelationRepo    AIRelationshipRepository
	AIAnalysisRepo    AIAnalysisResultRepository
	SearchRepo        search.SearchRepository
}
