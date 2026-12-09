package api

import (
	"encoding/json"
	"log"
	"net/http"
)

// apiError is a coded, user-safe error envelope.
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorEnvelope struct {
	Error apiError `json:"error"`
}

// statusFor maps an error code to its HTTP status code per SPEC §9.
func statusFor(code string) int {
	switch code {
	case "invalid_json", "unknown_skill", "duplicate_skill", "duplicate_target_skill",
		"duplicate_override_skill", "invalid_level", "invalid_years", "invalid_note",
		"invalid_goal_type", "invalid_goal_description", "invalid_goal_targets",
		"skill_already_in_profile", "invalid_skill_id", "invalid_step_payload",
		"invalid_provider", "invalid_model", "invalid_base_url", "missing_api_key":
		return http.StatusBadRequest
	case "goal_required", "step_not_completed", "already_promoted":
		return http.StatusConflict
	case "request_too_large":
		return http.StatusRequestEntityTooLarge
	case "unsupported_media_type":
		return http.StatusUnsupportedMediaType
	case "method_not_allowed":
		return http.StatusMethodNotAllowed
	case "forbidden":
		return http.StatusForbidden
	case "not_found", "step_not_found":
		return http.StatusNotFound
	case "internal_error":
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

// writeJSON writes a JSON response with the given status. After the headers
// are written an encode error can no longer change the response, so it is
// logged and discarded.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

// writeError writes a coded error envelope.
func writeError(w http.ResponseWriter, code, message string) {
	status := statusFor(code)
	writeJSON(w, status, errorEnvelope{Error: apiError{Code: code, Message: message}})
}

// writeInternal writes a generic 500 envelope and logs the sanitized error
// (method + path + error). It never logs request bodies, headers, API keys, or
// config values.
func writeInternal(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		log.Printf("internal error: %s %s: %v", r.Method, r.URL.Path, err)
	}
	writeError(w, "internal_error", "unexpected failure")
}
