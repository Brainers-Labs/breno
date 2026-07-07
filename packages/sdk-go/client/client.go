package client

import (
	"net/http"
	"time"

	"company-brain/sdk-go/middleware"
	"company-brain/sdk-go/services"
)

type Config struct {
	BaseURL    string
	Token      string
	MaxRetries int
	Timeout    time.Duration
}

type Client struct {
	httpClient *http.Client
	config     Config
	Memory     *services.MemoryService
}

func NewClient(cfg Config) *Client {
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

	return &Client{
		httpClient: httpClient,
		config:     cfg,
		Memory:     memSrv,
	}
}
