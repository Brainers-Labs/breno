package bootstrap

import "company-brain/api/internal/config"

// ServiceRegistry encapsulates initialized application/domain services
type ServiceRegistry struct {
	// Central placeholder registry for future domain services, e.g.:
	// IngestionService application.IngestionService
	// SearchService    application.SearchService
	// GraphRAGService  application.GraphRAGService
}

// NewServiceRegistry wires and resolves all domain services
func NewServiceRegistry(cfg *config.Config, container *Container) *ServiceRegistry {
	// Here we will wire concrete infrastructure implementations into service constructors:
	// repo := postgres.NewDocumentRepository(container.DB)
	// service := services.NewIngestionService(repo, ...)
	
	return &ServiceRegistry{}
}
