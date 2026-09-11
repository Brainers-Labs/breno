package client

import (
	"net/http"
	"time"

	"company-brain/sdk-go/middleware"
	"company-brain/sdk-go/services"
)

type Config struct {
	BaseURL     string
	Token       string
	WorkspaceID string
	MaxRetries  int
	Timeout     time.Duration
}

type Client struct {
	httpClient *http.Client
	config     Config
	Memory     *services.MemoryService
}

type Option func(*Config)

func WithWorkspace(workspaceID string) Option {
	return func(c *Config) { c.WorkspaceID = workspaceID }
}

func NewClient(cfg Config, opts ...Option) *Client {
	for _, o := range opts {
		o(&cfg)
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = 3
	}
	transport := &middleware.RetryRoundTripper{
		Next:       http.DefaultTransport,
		MaxRetries: cfg.MaxRetries,
		Backoff:    100 * time.Millisecond,
	}
	httpClient := &http.Client{
		Timeout:   cfg.Timeout,
		Transport: transport,
	}
	memSrv := services.NewMemoryService(cfg.BaseURL, cfg.Token, httpClient)
	if cfg.WorkspaceID != "" {
		memSrv.SetWorkspace(cfg.WorkspaceID)
	}
	return &Client{
		httpClient: httpClient,
		config:     cfg,
		Memory:     memSrv,
	}
}

func (c *Client) WithWorkspace(workspaceID string) *Client {
	c.config.WorkspaceID = workspaceID
	c.Memory.SetWorkspace(workspaceID)
	return c
}

func (c *Client) WorkspaceID() string { return c.config.WorkspaceID }
