package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidationError_StructuredFields(t *testing.T) {
	rec := httptest.NewRecorder()
	ValidationError(rec, []FieldError{
		{Field: "email", Message: "must be a valid email"},
		{Field: "age", Message: "must be positive"},
	})

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rec.Code)
	}

	var env struct {
		Success bool `json:"success"`
		Error   struct {
			Code    string       `json:"code"`
			Details []FieldError `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if env.Success || env.Error.Code != "VALIDATION_FAILED" {
		t.Errorf("unexpected envelope: %+v", env)
	}
	if len(env.Error.Details) != 2 || env.Error.Details[0].Field != "email" {
		t.Errorf("expected structured field errors, got %+v", env.Error.Details)
	}
}
