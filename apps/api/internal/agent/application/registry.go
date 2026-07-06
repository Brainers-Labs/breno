package application

import (
	"fmt"
	"sync"

	"company-brain/api/internal/agent/domain"
)

type AgentRegistry struct {
	mu     sync.RWMutex
	agents map[string]domain.Agent
}

func NewAgentRegistry() *AgentRegistry {
	return &AgentRegistry{
		agents: make(map[string]domain.Agent),
	}
}

func (r *AgentRegistry) Register(a domain.Agent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.agents[a.Name()] = a
}

func (r *AgentRegistry) Get(name string) (domain.Agent, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.agents[name]
	if !ok {
		return nil, fmt.Errorf("agent '%s' not registered", name)
	}
	return a, nil
}

func (r *AgentRegistry) List() []domain.Agent {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var list []domain.Agent
	for _, a := range r.agents {
		list = append(list, a)
	}
	return list
}
