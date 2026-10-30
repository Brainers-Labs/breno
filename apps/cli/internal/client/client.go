package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewClient(baseURL string, token string) *Client {
	return &Client{
		baseURL: baseURL,
		token:   token,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) SetToken(token string) {
	c.token = token
}

func (c *Client) GetToken() string {
	return c.token
}

func (c *Client) GetBaseURL() string {
	return c.baseURL
}

func (c *Client) request(method, path string, query map[string]string, body interface{}) ([]byte, error) {
	u, err := url.Parse(c.baseURL + path)
	if err != nil {
		return nil, fmt.Errorf("failed to parse url: %w", err)
	}

	if query != nil {
		q := u.Query()
		for k, v := range query {
			q.Set(k, v)
		}
		u.RawQuery = q.Encode()
	}

	var reqBody io.Reader
	if body != nil {
		jsonData, errMarshal := json.Marshal(body)
		if errMarshal != nil {
			return nil, fmt.Errorf("failed to marshal body: %w", errMarshal)
		}
		reqBody = bytes.NewBuffer(jsonData)
	}

	req, err := http.NewRequest(method, u.String(), reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Try to parse structured error
		var errorResponse struct {
			Success bool `json:"success"`
			Error   struct {
				Code    string `json:"code"`
				Message string `json:"message"`
				Hint    string `json:"hint"`
			} `json:"error"`
		}
		if errUnmarshal := json.Unmarshal(respBytes, &errorResponse); errUnmarshal == nil && errorResponse.Error.Message != "" {
			return nil, &APIError{
				code:    errorResponse.Error.Code,
				message: errorResponse.Error.Message,
				hint:    errorResponse.Error.Hint,
				status:  resp.StatusCode,
			}
		}
		return nil, &APIError{
			code:    "HTTP_ERROR",
			message: fmt.Sprintf("status: %d, response: %s", resp.StatusCode, string(respBytes)),
			status:  resp.StatusCode,
		}
	}

	return respBytes, nil
}

func (c *Client) Get(path string, query map[string]string) ([]byte, error) {
	return c.request("GET", path, query, nil)
}

func (c *Client) Post(path string, body interface{}) ([]byte, error) {
	return c.request("POST", path, nil, body)
}

func (c *Client) Delete(path string) ([]byte, error) {
	return c.request("DELETE", path, nil, nil)
}

type APIError struct {
	code    string
	message string
	hint    string
	status  int
}

func (e *APIError) Error() string {
	return e.message
}

func (e *APIError) Code() string {
	return e.code
}

func (e *APIError) Hint() string {
	return e.hint
}

func (e *APIError) Status() int {
	return e.status
}
