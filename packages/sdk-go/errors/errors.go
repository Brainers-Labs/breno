package errors

import (
	"fmt"
)

const (
	CodeForbidden          = "FORBIDDEN"
	CodeWorkspaceBoundary  = "WORKSPACE_BOUNDARY"
	CodeSensitivityDenied  = "SENSITIVITY_DENIED"
	CodeNotFound           = "NOT_FOUND"
	CodeInvalidRequest     = "INVALID_REQUEST"
)

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"-"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("api error [%d - %s]: %s", e.Status, e.Code, e.Message)
}

func IsForbidden(err error) bool {
	var apiErr *APIError
	if ok := AsAPIError(err, &apiErr); ok {
		return apiErr.Code == CodeForbidden || apiErr.Code == CodeWorkspaceBoundary || apiErr.Code == CodeSensitivityDenied
	}
	return false
}

func AsAPIError(err error, target **APIError) bool {
	if err == nil {
		return false
	}
	if e, ok := err.(*APIError); ok {
		*target = e
		return true
	}
	return false
}

func FromStatus(status int, body string) *APIError {
	code := CodeInvalidRequest
	switch status {
	case 403:
		if containsSensitivity(body) || containsWorkspace(body) {
			if containsSensitivity(body) {
				code = CodeSensitivityDenied
			} else {
				code = CodeWorkspaceBoundary
			}
		} else {
			code = CodeForbidden
		}
	case 404:
		code = CodeNotFound
	}
	return &APIError{Code: code, Message: body, Status: status}
}

func containsSensitivity(s string) bool {
	return len(s) >= 11 && (hasSubstr(s, "sensitivity") || hasSubstr(s, "SENSITIVITY"))
}

func containsWorkspace(s string) bool {
	return hasSubstr(s, "workspace") || hasSubstr(s, "WORKSPACE") || hasSubstr(s, "boundary")
}

func hasSubstr(s, sub string) bool {
	return len(s) >= len(sub) && searchSubstr(s, sub)
}

func searchSubstr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
