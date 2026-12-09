package api

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/agent"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/service"
)

// handlers holds the dependencies for HTTP handlers.
type handlers struct {
	svc      *service.Service
	tax      *domain.Taxonomy
	agentSvc *agent.Service
}

type taxonomyResponse struct {
	Skills []*domain.Skill `json:"skills"`
}

type profileRequest struct {
	Skills []domain.ProfileSkill `json:"skills"`
	Goal   *domain.Goal          `json:"goal"`
}

type overridesRequest struct {
	Added   []int `json:"added"`
	Removed []int `json:"removed"`
}

type stepRequest struct {
	Completed *bool   `json:"completed"`
	Note      *string `json:"note"` // nil preserves the existing note; "" clears it
}

type stepNoteRequest struct {
	Text string `json:"text"`
}

type gapResponse struct {
	Automatic []domain.Skill `json:"automatic"`
	Added     []domain.Skill `json:"added"`
	Removed   []domain.Skill `json:"removed"`
	Effective []domain.Skill `json:"effective"`
}

type promoteResponse struct {
	Profile domain.Profile  `json:"profile"`
	Gap     gapResponse     `json:"gap"`
	Path    domain.PathView `json:"path"`
}

func (h *handlers) handleTaxonomy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, taxonomyResponse{Skills: h.tax.Skills()})
}

func (h *handlers) handleProfile(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		p, err := h.svc.Profile()
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, p)
		return
	case http.MethodPut:
	default:
		writeError(w, "method_not_allowed", "GET or PUT required")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, "invalid_json", "could not read request body")
		return
	}

	var req profileRequest
	if err := MustReadJSON(body, &req); err != nil {
		writeError(w, "invalid_json", "malformed request body: "+err.Error())
		return
	}
	if req.Skills == nil {
		req.Skills = []domain.ProfileSkill{}
	}

	p, err := h.svc.SaveProfile(req.Skills, req.Goal)
	if err != nil {
		if verr, ok := domain.AsValidationError(err); ok {
			writeError(w, verr.Code, verr.Message)
			return
		}
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *handlers) handleGap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, "method_not_allowed", "GET required")
		return
	}
	gv, err := h.svc.Gap()
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, gapResponse{
		Automatic: gv.Automatic,
		Added:     gv.Added,
		Removed:   gv.Removed,
		Effective: gv.Effective,
	})
}

func (h *handlers) handleGapOverrides(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeError(w, "method_not_allowed", "PUT required")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, "invalid_json", "could not read request body")
		return
	}

	var req overridesRequest
	if err := MustReadJSON(body, &req); err != nil {
		writeError(w, "invalid_json", "malformed request body: "+err.Error())
		return
	}

	gv, err := h.svc.SetOverrides(req.Added, req.Removed)
	if err != nil {
		if verr, ok := domain.AsValidationError(err); ok {
			writeError(w, verr.Code, verr.Message)
			return
		}
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, gapResponse{
		Automatic: gv.Automatic,
		Added:     gv.Added,
		Removed:   gv.Removed,
		Effective: gv.Effective,
	})
}

func (h *handlers) handlePath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, "method_not_allowed", "GET required")
		return
	}
	pv, err := h.svc.Path()
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pv)
}

func (h *handlers) handleStep(w http.ResponseWriter, r *http.Request) {
	const prefix = "/api/path/steps/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		writeError(w, "not_found", "unknown path")
		return
	}
	rest := r.URL.Path[len(prefix):]
	if strings.HasSuffix(rest, "/notes") {
		h.handleStepNote(w, r, strings.TrimSuffix(rest, "/notes"))
		return
	}
	if strings.HasSuffix(rest, "/promote") {
		h.handleStepPromote(w, r, strings.TrimSuffix(rest, "/promote"))
		return
	}

	if r.Method != http.MethodPut {
		writeError(w, "method_not_allowed", "PUT required")
		return
	}

	skillID, ok := parseStepSkillID(w, rest)
	if !ok {
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, "invalid_json", "could not read request body")
		return
	}

	var req stepRequest
	if err := MustReadJSON(body, &req); err != nil {
		writeError(w, "invalid_json", "malformed request body: "+err.Error())
		return
	}
	if req.Completed == nil {
		writeError(w, "invalid_step_payload", "completed is required")
		return
	}

	pv, err := h.svc.UpdateStep(skillID, *req.Completed, req.Note)
	if err != nil {
		if verr, ok := domain.AsValidationError(err); ok {
			writeError(w, verr.Code, verr.Message)
			return
		}
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pv)
}

func (h *handlers) handleStepNote(w http.ResponseWriter, r *http.Request, idStr string) {
	if r.Method != http.MethodPost {
		writeError(w, "method_not_allowed", "POST required")
		return
	}

	skillID, ok := parseStepSkillID(w, idStr)
	if !ok {
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, "invalid_json", "could not read request body")
		return
	}

	var req stepNoteRequest
	if err := MustReadJSON(body, &req); err != nil {
		writeError(w, "invalid_json", "malformed request body: "+err.Error())
		return
	}

	pv, err := h.svc.AddStepNote(skillID, req.Text)
	if err != nil {
		if verr, ok := domain.AsValidationError(err); ok {
			writeError(w, verr.Code, verr.Message)
			return
		}
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pv)
}

func (h *handlers) handleStepPromote(w http.ResponseWriter, r *http.Request, idStr string) {
	if r.Method != http.MethodPost {
		writeError(w, "method_not_allowed", "POST required")
		return
	}

	skillID, ok := parseStepSkillID(w, idStr)
	if !ok {
		return
	}

	pv, err := h.svc.PromoteStep(skillID)
	if err != nil {
		if verr, ok := domain.AsValidationError(err); ok {
			writeError(w, verr.Code, verr.Message)
			return
		}
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, promoteResponse{
		Profile: pv.Profile,
		Gap: gapResponse{
			Automatic: pv.Gap.Automatic,
			Added:     pv.Gap.Added,
			Removed:   pv.Gap.Removed,
			Effective: pv.Gap.Effective,
		},
		Path: pv.Path,
	})
}

func parseStepSkillID(w http.ResponseWriter, idStr string) (int, bool) {
	if idStr == "" || strings.Contains(idStr, "/") {
		writeError(w, "invalid_skill_id", "skill id must be an integer")
		return 0, false
	}
	skillID, err := strconv.Atoi(idStr)
	if err != nil {
		writeError(w, "invalid_skill_id", "skill id must be an integer")
		return 0, false
	}
	return skillID, true
}

func (h *handlers) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, "method_not_allowed", "GET required")
		return
	}
	path := r.URL.Path
	switch path {
	case "/":
		path = "/index.html"
	case "/app.js", "/style.css":
	default:
		writeError(w, "not_found", "unknown path")
		return
	}
	data, err := staticFS.ReadFile("static" + path)
	if err != nil {
		writeError(w, "not_found", "unknown path")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case path == "/app.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case path == "/style.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	default:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
