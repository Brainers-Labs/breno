package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
)

// ErrToolNotFound is returned by ExecuteTool for an unregistered name.
var ErrToolNotFound = errors.New("unknown tool")

// ErrInvalidArguments wraps arguments that are not a JSON object.
var ErrInvalidArguments = errors.New("invalid tool arguments")

// ToolAnnotations are the MCP behaviour hints clients (ChatGPT, Claude) use
// to decide whether a call needs confirmation.
type ToolAnnotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    bool   `json:"readOnlyHint"`
	DestructiveHint bool   `json:"destructiveHint"`
	IdempotentHint  bool   `json:"idempotentHint"`
	OpenWorldHint   bool   `json:"openWorldHint"`
}

type ToolHandler func(ctx context.Context, arguments map[string]interface{}) (interface{}, error)
type PromptHandler func(ctx context.Context, arguments map[string]string) (string, error)
type ResourceHandler func(ctx context.Context, uri string) (string, error)

type Tool struct {
	Name        string                 `json:"name"`
	Title       string                 `json:"title,omitempty"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
	Annotations *ToolAnnotations       `json:"annotations,omitempty"`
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

// ResourceTemplate advertises a family of resources (MCP resource
// templates): the concrete URIs are per-user live data, so unauthenticated
// surfaces can only show the pattern, never instances.
type ResourceTemplate struct {
	URITemplate string `json:"uriTemplate"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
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

// Register adds a fully described tool (title and annotations included).
func (r *ToolRegistry) Register(t Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t.InputSchema == nil {
		t.InputSchema = map[string]interface{}{"type": "object"}
	}
	r.tools[t.Name] = t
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
	list := make([]Tool, 0, len(r.tools))
	for _, t := range r.tools {
		if t.InputSchema == nil {
			t.InputSchema = map[string]interface{}{"type": "object"}
		}
		list = append(list, t)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

func (r *ToolRegistry) ListPrompts() []Prompt {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := make([]Prompt, 0, len(r.prompts))
	for _, p := range r.prompts {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

// GetPrompt returns a registered prompt by name.
func (r *ToolRegistry) GetPrompt(name string) (Prompt, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.prompts[name]
	return p, ok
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
		return nil, fmt.Errorf("%w: %s", ErrToolNotFound, name)
	}

	var args map[string]interface{}
	if len(argsRaw) > 0 && string(argsRaw) != "null" {
		if err := json.Unmarshal(argsRaw, &args); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidArguments, err)
		}
	}
	if args == nil {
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

// HasTool reports whether name is registered.
func (r *ToolRegistry) HasTool(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.tools[name]
	return ok
}
