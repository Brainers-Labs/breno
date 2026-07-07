package response

import (
	"encoding/json"
	"net/http"
)

// SuccessEnvelope defines the standard success JSON wrapper
type SuccessEnvelope struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Meta    interface{} `json:"meta,omitempty"`
}

// ErrorEnvelope defines the standard error JSON wrapper
type ErrorEnvelope struct {
	Success bool         `json:"success"`
	Error   ErrorDetails `json:"error"`
}

// ErrorDetails holds the standard fields for error disclosures
type ErrorDetails struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Details interface{} `json:"details,omitempty"`
}

// JSON sends a standard success response
func JSON(w http.ResponseWriter, statusCode int, data interface{}, meta interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	envelope := SuccessEnvelope{
		Success: true,
		Data:    data,
		Meta:    meta,
	}

	_ = json.NewEncoder(w).Encode(envelope)
}

// Error sends a standard structured error response
func Error(w http.ResponseWriter, statusCode int, code string, message string, details interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	envelope := ErrorEnvelope{
		Success: false,
		Error: ErrorDetails{
			Code:    code,
			Message: message,
			Details: details,
		},
	}

	_ = json.NewEncoder(w).Encode(envelope)
}

// FieldError is a machine-readable, per-field validation failure (H4.3), so
// clients can map errors to form fields instead of parsing a message string.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError returns 422 with structured field errors in details.
func ValidationError(w http.ResponseWriter, fields []FieldError) {
	Error(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "one or more fields are invalid", fields)
}
