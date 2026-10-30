package context

import (
	"io"
	"log"
)

type ConfigManager interface {
	Get(key string) interface{}
	Set(key string, val interface{}) error
	Save() error
}

type APIClient interface {
	Get(path string, query map[string]string) ([]byte, error)
	Post(path string, body interface{}) ([]byte, error)
	Delete(path string) ([]byte, error)
	SetToken(token string)
	GetToken() string
	GetBaseURL() string
}

type OutputRenderer interface {
	Render(data interface{}, err error)
	Format() string
}

// Context carries global command configurations, output helpers, and lifecycle runners
type Context struct {
	Config      ConfigManager
	Client      APIClient
	Renderer    OutputRenderer
	Logger      *log.Logger
	ProfileName string
	Stdout      io.Writer
	Stderr      io.Writer
	Stdin       io.Reader
}
