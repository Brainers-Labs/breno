package errors

import (
	"fmt"
	"net/http"
)

// AppError represents a standard error in the application layer
type AppError struct {
	Code       string      `json:"code"`
	Message    string      `json:"message"`
	HTTPStatus int         `json:"-"`
	Details    interface{} `json:"details,omitempty"`
	Err        error       `json:"-"`
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// New AppError factory
func New(code, message string, httpStatus int, err error) *AppError {
	return &AppError{
		Code:       code,
		Message:    message,
		HTTPStatus: httpStatus,
		Err:        err,
	}
}

// Pre-defined Custom Core Error sets for standard mapping
var (
	ErrInvalidPayload = &AppError{
		Code:       "INVALID_PAYLOAD_FORMAT",
		Message:    "The provided JSON payload fails verification constraints.",
		HTTPStatus: http.StatusBadRequest,
	}
	
	ErrUnauthorized = &AppError{
		Code:       "UNAUTHORIZED_ACCESS",
		Message:    "Request is unauthenticated. Please check authorization token credentials.",
		HTTPStatus: http.StatusUnauthorized,
	}
	
	ErrNotFound = &AppError{
		Code:       "RESOURCE_NOT_FOUND",
		Message:    "The requested resource could not be found.",
		HTTPStatus: http.StatusNotFound,
	}
	
	ErrInternalServer = &AppError{
		Code:       "INTERNAL_SERVER_ERROR",
		Message:    "An unexpected error occurred processing the request.",
		HTTPStatus: http.StatusInternalServerError,
	}
	
	ErrRateLimitExceeded = &AppError{
		Code:       "RATE_LIMIT_EXCEEDED",
		Message:    "Request rate limits have been exceeded. Please retry later.",
		HTTPStatus: http.StatusTooManyRequests,
	}
)
