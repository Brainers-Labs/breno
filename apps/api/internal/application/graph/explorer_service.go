package graph

import (
	"company-brain/api/internal/domain/graph"
	"context"
)

type ExplorerService struct {
	repo graph.Repository
}

func NewExplorerService(repo graph.Repository) *ExplorerService {
	return &ExplorerService{repo: repo}
}

func (s *ExplorerService) GetGraph(ctx context.Context, filters map[string]interface{}, limit, offset int) ([]*graph.Entity, []*graph.Relationship, error) {
	if limit <= 0 {
		limit = 200
	}
	nodes, err := s.repo.GetNodes(ctx, filters, limit, offset)
	if err != nil {
		return nil, nil, err
	}
	edges, err := s.repo.GetEdges(ctx, limit, offset)
	if err != nil {
		return nil, nil, err
	}
	return nodes, edges, nil
}

func (s *ExplorerService) GetNodeByID(ctx context.Context, id string) (*graph.Entity, error) {
	return s.repo.GetNodeByID(ctx, id)
}

func (s *ExplorerService) GetNodeRelationships(ctx context.Context, id string) ([]*graph.Relationship, error) {
	return s.repo.GetNodeRelationships(ctx, id)
}

func (s *ExplorerService) GetNodeEvidence(ctx context.Context, id string) ([]*graph.Evidence, error) {
	return s.repo.GetNodeEvidence(ctx, id)
}

func (s *ExplorerService) GetDocumentEntities(ctx context.Context, docID string) ([]*graph.Entity, error) {
	return s.repo.GetDocumentEntities(ctx, docID)
}

func (s *ExplorerService) GetSubgraph(ctx context.Context, rootID string, depth int) ([]*graph.Entity, []*graph.Relationship, error) {
	if depth <= 0 {
		depth = 2
	}
	return s.repo.GetSubgraph(ctx, rootID, depth)
}
