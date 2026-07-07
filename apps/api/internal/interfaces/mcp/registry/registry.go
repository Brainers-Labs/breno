package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

type ToolHandler func(ctx context.Context, arguments map[string]interface{}) (interface{}, error)
type PromptHandler func(ctx context.Context, arguments map[string]string) (string, error)
type ResourceHandler func(ctx context.Context, uri string) (string, error)

type Tool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
	Handler     ToolHandler            `json:"-"`
}

type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

type Prompt struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
	Handler     PromptHandler    `json:"-"`
}

type Resource struct {
	URI         string          `json:"uri"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	MimeType    string          `json:"mimeType,omitempty"`
	Handler     ResourceHandler `json:"-"`
}

type ToolRegistry struct {
	mu        sync.RWMutex
	tools     map[string]Tool
	prompts   map[string]Prompt
	resources map[string]Resource
}

func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{
		tools:     make(map[string]Tool),
		prompts:   make(map[string]Prompt),
		resources: make(map[string]Resource),
	}
}

func (r *ToolRegistry) RegisterTool(name, desc string, schema map[string]interface{}, handler ToolHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tools[name] = Tool{
		Name:        name,
		Description: desc,
		InputSchema: schema,
		Handler:     handler,
	}
}

func (r *ToolRegistry) RegisterPrompt(name, desc string, args []PromptArgument, handler PromptHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prompts[name] = Prompt{
		Name:        name,
		Description: desc,
		Arguments:   args,
		Handler:     handler,
	}
}

func (r *ToolRegistry) RegisterResource(uri, name, desc, mime string, handler ResourceHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resources[uri] = Resource{
		URI:         uri,
		Name:        name,
		Description: desc,
		MimeType:    mime,
		Handler:     handler,
	}
}

func (r *ToolRegistry) ListTools() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var list []Tool
	for _, t := range r.tools {
		list = append(list, t)
	}
	return list
}

func (r *ToolRegistry) ListPrompts() []Prompt {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var list []Prompt
	for _, p := range r.prompts {
		list = append(list, p)
	}
	return list
}

func (r *ToolRegistry) ListResources() []Resource {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var list []Resource
	for _, res := range r.resources {
		list = append(list, res)
	}
	return list
}

func (r *ToolRegistry) ExecuteTool(ctx context.Context, name string, argsRaw json.RawMessage) (interface{}, error) {
	r.mu.RLock()
	t, exists := r.tools[name]
	r.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("tool not found: %s", name)
	}

	var args map[string]interface{}
	if len(argsRaw) > 0 && string(argsRaw) != "null" {
		if err := json.Unmarshal(argsRaw, &args); err != nil {
			return nil, fmt.Errorf("failed to parse tool arguments: %w", err)
		}
	} else {
		args = make(map[string]interface{})
	}

	return t.Handler(ctx, args)
}

func (r *ToolRegistry) ExecutePrompt(ctx context.Context, name string, args map[string]string) (string, error) {
	r.mu.RLock()
	p, exists := r.prompts[name]
	r.mu.RUnlock()

	if !exists {
		return "", fmt.Errorf("prompt template not found: %s", name)
	}

	return p.Handler(ctx, args)
}

func (r *ToolRegistry) ExecuteResource(ctx context.Context, uri string) (string, error) {
	r.mu.RLock()
	res, exists := r.resources[uri]
	r.mu.RUnlock()

	if !exists {
		return "", fmt.Errorf("resource not found: %s", uri)
	}

	return res.Handler(ctx, uri)
}
