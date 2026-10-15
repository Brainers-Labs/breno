package askbreno

import (
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/shared/response"
)

// Handler serves a question and its conversation for one audience.
// The public route is unauthenticated and rate-limited by the router; the admin
// route is mounted behind an administrator's session.
func (s *Service) Handler(aud Audience) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Messages []Message `json:"messages"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "invalid request body", nil)
			return
		}
		if err := Validate(in.Messages); err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
			return
		}
		ans, err := s.Ask(r.Context(), aud, in.Messages)
		switch {
		case errors.Is(err, ErrBusy):
			response.Error(w, http.StatusTooManyRequests, "ASK_BRENO_BUSY", "Ask Breno has reached its limit for today. The documentation is at /docs, or write to contact@breno.ng.", nil)
		case errors.Is(err, ErrUnavailable):
			response.Error(w, http.StatusServiceUnavailable, "ASK_BRENO_UNAVAILABLE", "Ask Breno is not available right now. The documentation is at /docs, or write to contact@breno.ng.", nil)
		case err != nil:
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		default:
			response.JSON(w, http.StatusOK, ans, nil)
		}
	})
}
