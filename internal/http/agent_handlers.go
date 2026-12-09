package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/agent"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

type agentConfigRequest struct {
	Provider agent.ProviderID `json:"provider"`
	APIKey   string           `json:"apiKey"`
	Model    string           `json:"model"`
	BaseURL  string           `json:"baseUrl,omitempty"`
}

type agentPlanRequest struct {
	SimulateFailure bool                     `json:"simulateFailure"`
	Adaptation      *agent.AdaptationSummary `json:"adaptation,omitempty"`
}

type agentSuggestRequest struct {
	GoalType        string `json:"goalType"`
	Description     string `json:"description"`
	SimulateFailure bool   `json:"simulateFailure"`
}

// snapshotInput builds an agent.Input from a single service snapshot (profile
// + path under one RLock) so the path and fingerprint are consistent.
func (h *handlers) snapshotInput() (agent.Input, error) {
	profile, path, err := h.svc.Snapshot()
	if err != nil {
		return agent.Input{}, err
	}
	return agent.Input{Profile: profile, Path: path}, nil
}

func (h *handlers) handleAgentStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, "method_not_allowed", "GET required")
		return
	}
	input, err := h.snapshotInput()
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	status, err := h.agentSvc.Status(input)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *handlers) handleAgentConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPut:
	case http.MethodDelete:
	default:
		writeError(w, "method_not_allowed", "PUT or DELETE required")
		return
	}

	input, err := h.snapshotInput()
	if err != nil {
		writeInternal(w, r, err)
		return
	}

	if r.Method == http.MethodDelete {
		status, err := h.agentSvc.ClearConfig(input)
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, status)
		return
	}

	// PUT: save config.
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, "invalid_json", "could not read request body")
		return
	}

	var req agentConfigRequest
	if err := MustReadJSON(body, &req); err != nil {
		writeError(w, "invalid_json", "malformed request body: "+err.Error())
		return
	}

	cfg := agent.Config{
		Provider: req.Provider,
		APIKey:   req.APIKey,
		Model:    req.Model,
		BaseURL:  req.BaseURL,
	}
	status, err := h.agentSvc.SaveConfig(input, cfg)
	if err != nil {
		var verr agent.ValidationError
		if errors.As(err, &verr) {
			writeError(w, verr.Code, verr.Message)
			return
		}
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *handlers) handleAgentPlan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, "method_not_allowed", "POST required")
		return
	}
	input, err := h.snapshotInput()
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, "invalid_json", "could not read request body")
		return
	}
	var req agentPlanRequest
	if err := MustReadJSON(body, &req); err != nil {
		writeError(w, "invalid_json", "malformed request body: "+err.Error())
		return
	}
	result, err := h.agentSvc.Plan(r.Context(), input, req.SimulateFailure)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *handlers) handleAgentSuggest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, "method_not_allowed", "POST required")
		return
	}
	input, err := h.snapshotInput()
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, "invalid_json", "could not read request body")
		return
	}
	var req agentSuggestRequest
	if err := MustReadJSON(body, &req); err != nil {
		writeError(w, "invalid_json", "malformed request body: "+err.Error())
		return
	}
	if err := validateSuggestRequest(req); err != nil {
		if verr, ok := domain.AsValidationError(err); ok {
			writeError(w, verr.Code, verr.Message)
			return
		}
		writeInternal(w, r, err)
		return
	}
	result, err := h.agentSvc.Suggest(r.Context(), input, req.GoalType, req.Description, req.SimulateFailure)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *handlers) handleAgentReplan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, "method_not_allowed", "POST required")
		return
	}
	input, err := h.snapshotInput()
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, "invalid_json", "could not read request body")
		return
	}
	var req agentPlanRequest
	if err := MustReadJSON(body, &req); err != nil {
		writeError(w, "invalid_json", "malformed request body: "+err.Error())
		return
	}
	input.Adaptation = req.Adaptation
	result, err := h.agentSvc.Replan(r.Context(), input, req.SimulateFailure)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func validateSuggestRequest(req agentSuggestRequest) error {
	if !domain.ValidGoalType(domain.GoalType(req.GoalType)) {
		return domain.ValidationError{Code: "invalid_goal_type", Field: "goalType", Message: "type must be role, project or new_stack"}
	}
	desc := strings.TrimSpace(req.Description)
	if desc == "" {
		return domain.ValidationError{Code: "invalid_goal_description", Field: "description", Message: "description must not be blank"}
	}
	if utf8.RuneCountInString(desc) > domain.MaxGoalDescriptionRunes {
		return domain.ValidationError{Code: "invalid_goal_description", Field: "description", Message: fmt.Sprintf("description must be at most %d runes", domain.MaxGoalDescriptionRunes)}
	}
	return nil
}
