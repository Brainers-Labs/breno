package errors

import (
	"fmt"
)

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("api error [%d - %s]: %s", e.Status, e.Code, e.Message)
}
