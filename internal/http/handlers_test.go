package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/service"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/storage"
)

func newTestSuite(t *testing.T) (*service.Service, *domain.Taxonomy) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "skills.json")
	data := `[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33},
		{"id": 52, "name": "Golang", "parent_id": null},
		{"id": 13, "name": "Docker", "parent_id": null}
	]`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	tax, err := domain.LoadTaxonomy(path)
	if err != nil {
		t.Fatal(err)
	}
	store := storage.NewFileStore(filepath.Join(t.TempDir(), "state.json"))
	svc, err := service.NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	return svc, tax
}

func req(method, path string, body any) *http.Request {
	var r io.Reader = http.NoBody
	if body != nil {
		b, _ := json.Marshal(body)
		r = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, path, r)
	req.Header.Set("Content-Type", "application/json")
	// httptest requests carry no Host by default; the Host/Origin guard
	// (AC-4) requires a loopback Host, so set one explicitly here. This does
	// not weaken the guard — production requests always carry Host.
	req.Host = "127.0.0.1:8080"
	return req
}

func exec(mux *http.ServeMux, method, path string, body any) *httptest.ResponseRecorder {
	r := req(method, path, body)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func bodyOf(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("not json: %s", w.Body.String())
	}
	return v
}

func codeOf(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var v map[string]any
	json.Unmarshal(w.Body.Bytes(), &v)
	err, _ := v["error"].(map[string]any)
	if err == nil {
		return ""
	}
	c, _ := err["code"].(string)
	return c
}

func idsOf(v []any) []int {
	out := []int{}
	for _, x := range v {
		m := x.(map[string]any)
		out = append(out, int(m["id"].(float64)))
	}
	return out
}

func sliceEq(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTaxonomyGet(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "GET", "/api/taxonomy", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	b := bodyOf(t, w)
	skills, _ := b["skills"].([]any)
	if len(skills) != 5 {
		t.Fatalf("expected 5 skills, got %d", len(skills))
	}
}

func TestProfileZeroSkills(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "PUT", "/api/profile", map[string]any{"skills": []any{}, "goal": nil})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if got := b["skills"].([]any); len(got) != 0 {
		t.Fatalf("expected empty skills, got %v", got)
	}
	if b["goal"] != nil {
		t.Fatalf("expected null goal, got %v", b["goal"])
	}
}

func TestProfileWithGoal(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	body := map[string]any{
		"skills": []any{},
		"goal": map[string]any{
			"type":         "role",
			"description":  "Go backend",
			"targetSkills": []any{52},
		},
	}
	w := exec(mux, "PUT", "/api/profile", body)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	g := b["goal"].(map[string]any)
	if g["type"] != "role" || g["description"] != "Go backend" {
		t.Fatalf("unexpected goal: %v", g)
	}
	ts := g["targetSkills"].([]any)
	if len(ts) != 1 || ts[0] != float64(52) {
		t.Fatalf("unexpected targets: %v", ts)
	}
}

func TestProfileValidation(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	cases := []struct {
		name string
		body map[string]any
		code string
	}{
		{"unknown_skill", map[string]any{"skills": []any{map[string]any{"skillId": 999, "level": "Beginner", "years": 1}}, "goal": nil}, "unknown_skill"},
		{"invalid_level", map[string]any{"skills": []any{map[string]any{"skillId": 7, "level": "Expert", "years": 1}}, "goal": nil}, "invalid_level"},
		{"invalid_years", map[string]any{"skills": []any{map[string]any{"skillId": 7, "level": "Beginner", "years": -1}}, "goal": nil}, "invalid_years"},
		{"duplicate_skill", map[string]any{"skills": []any{map[string]any{"skillId": 7, "level": "Beginner", "years": 1}, map[string]any{"skillId": 7, "level": "Advanced", "years": 2}}, "goal": nil}, "duplicate_skill"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := exec(mux, "PUT", "/api/profile", tc.body)
			if w.Code != 400 || codeOf(t, w) != tc.code {
				t.Fatalf("expected 400 %s, got %d %s", tc.code, w.Code, w.Body.String())
			}
		})
	}
}

func TestGoalValidation(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	cases := []struct {
		name string
		goal map[string]any
		code string
	}{
		{"invalid_goal_type", map[string]any{"type": "boss", "description": "x", "targetSkills": []any{52}}, "invalid_goal_type"},
		{"invalid_goal_description", map[string]any{"type": "role", "description": "   ", "targetSkills": []any{52}}, "invalid_goal_description"},
		{"invalid_goal_targets", map[string]any{"type": "role", "description": "x", "targetSkills": []any{}}, "invalid_goal_targets"},
		{"unknown_target", map[string]any{"type": "role", "description": "x", "targetSkills": []any{999}}, "unknown_skill"},
		{"duplicate_target", map[string]any{"type": "role", "description": "x", "targetSkills": []any{52, 52}}, "duplicate_target_skill"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := exec(mux, "PUT", "/api/profile", map[string]any{"skills": []any{}, "goal": tc.goal})
			if w.Code != 400 || codeOf(t, w) != tc.code {
				t.Fatalf("expected 400 %s, got %d %s", tc.code, w.Code, w.Body.String())
			}
		})
	}
}

func TestMalformedJSONAndMediaType(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	r, _ := http.NewRequest("PUT", "/api/profile", strings.NewReader("{not json"))
	r.Header.Set("Content-Type", "application/json")
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 400 || codeOf(t, w) != "invalid_json" {
		t.Fatalf("expected invalid_json, got %d %s", w.Code, w.Body.String())
	}

	w = exec(mux, "PUT", "/api/profile", map[string]any{"skills": []any{}, "goal": nil, "gapOverrides": map[string]any{}})
	if w.Code != 400 || codeOf(t, w) != "invalid_json" {
		t.Fatalf("expected invalid_json unknown field, got %d %s", w.Code, w.Body.String())
	}

	r, _ = http.NewRequest("PUT", "/api/profile", strings.NewReader(`{"skills":[],"goal":null}`))
	r.Header.Set("Content-Type", "text/plain")
	r.Host = "127.0.0.1:8080"
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 415 || codeOf(t, w) != "unsupported_media_type" {
		t.Fatalf("expected 415, got %d %s", w.Code, w.Body.String())
	}
}

func TestMethodAndNotFound(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	w := exec(mux, "POST", "/api/taxonomy", nil)
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405, got %d %s", w.Code, w.Body.String())
	}

	w = exec(mux, "GET", "/api/nope", nil)
	if w.Code != 404 || codeOf(t, w) != "not_found" {
		t.Fatalf("expected 404, got %d %s", w.Code, w.Body.String())
	}

	w = exec(mux, "GET", "/nope", nil)
	if w.Code != 404 {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

// TestProfileMethodNotAllowed covers the default branch of handleProfile
// (POST on /api/profile returns 405 method_not_allowed).
func TestProfileMethodNotAllowed(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "POST", "/api/profile", map[string]any{"skills": []any{}, "goal": nil})
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405 method_not_allowed, got %d %s", w.Code, w.Body.String())
	}
}

// TestGapMethodNotAllowed covers the default branch of handleGap
// (POST on /api/gap returns 405 method_not_allowed).
func TestGapMethodNotAllowed(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "POST", "/api/gap", nil)
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405 method_not_allowed, got %d %s", w.Code, w.Body.String())
	}
}

func TestGapAndOverrides(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	w := exec(mux, "GET", "/api/gap", nil)
	b := bodyOf(t, w)
	if len(b["automatic"].([]any)) != 0 {
		t.Fatalf("expected empty automatic, got %v", b["automatic"])
	}
	w = exec(mux, "PUT", "/api/gap/overrides", map[string]any{"added": []any{13}, "removed": []any{}})
	if w.Code != 409 || codeOf(t, w) != "goal_required" {
		t.Fatalf("expected 409 goal_required, got %d %s", w.Code, w.Body.String())
	}

	exec(mux, "PUT", "/api/profile", map[string]any{
		"skills": []any{},
		"goal":   map[string]any{"type": "role", "description": "x", "targetSkills": []any{113}},
	})

	w = exec(mux, "GET", "/api/gap", nil)
	b = bodyOf(t, w)
	auto := idsOf(b["automatic"].([]any))
	if !sliceEq(auto, []int{7, 33, 113}) {
		t.Fatalf("automatic = %v", auto)
	}

	w = exec(mux, "PUT", "/api/gap/overrides", map[string]any{"added": []any{13}, "removed": []any{}})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	b = bodyOf(t, w)
	eff := idsOf(b["effective"].([]any))
	if !sliceEq(eff, []int{13, 7, 33, 113}) {
		t.Fatalf("effective = %v", eff)
	}

	w = exec(mux, "PUT", "/api/gap/overrides", map[string]any{"added": []any{13, 113}, "removed": []any{113}})
	b = bodyOf(t, w)
	if !sliceEq(idsOf(b["added"].([]any)), []int{13}) {
		t.Fatalf("added normalized = %v", idsOf(b["added"].([]any)))
	}
	if !sliceEq(idsOf(b["removed"].([]any)), []int{113}) {
		t.Fatalf("removed = %v", idsOf(b["removed"].([]any)))
	}
	eff = idsOf(b["effective"].([]any))
	if !sliceEq(eff, []int{13, 7, 33}) {
		t.Fatalf("effective after removal = %v", eff)
	}
}

func TestGapNoGoalAfterClearingGoal(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	// Set a goal with an override added.
	exec(mux, "PUT", "/api/profile", map[string]any{
		"skills": []any{},
		"goal":   map[string]any{"type": "role", "description": "x", "targetSkills": []any{113}},
	})
	exec(mux, "PUT", "/api/gap/overrides", map[string]any{"added": []any{13}, "removed": []any{}})

	// Clear the goal.
	w := exec(mux, "PUT", "/api/profile", map[string]any{"skills": []any{}, "goal": nil})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}

	// Gap must have empty automatic and effective; added still echoed.
	w = exec(mux, "GET", "/api/gap", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if len(b["automatic"].([]any)) != 0 {
		t.Fatalf("expected empty automatic, got %v", b["automatic"])
	}
	if len(b["effective"].([]any)) != 0 {
		t.Fatalf("expected empty effective, got %v", b["effective"])
	}
	added := idsOf(b["added"].([]any))
	if !sliceEq(added, []int{13}) {
		t.Fatalf("expected added echoed [13], got %v", added)
	}
}

func TestTrailingJSONRejected(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	cases := []string{
		`{"skills":[],"goal":null}]`,
		`{"skills":[],"goal":null} }`,
		`{"skills":[],"goal":null}trailing`,
		`{"skills":[],"goal":null}"extra"`,
	}
	for _, body := range cases {
		r, _ := http.NewRequest("PUT", "/api/profile", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Host = "127.0.0.1:8080"
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 400 || codeOf(t, w) != "invalid_json" {
			t.Fatalf("body %q: expected 400 invalid_json, got %d %s", body, w.Code, w.Body.String())
		}
	}
}

func TestTrailingWhitespaceAccepted(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	r, _ := http.NewRequest("PUT", "/api/profile", strings.NewReader(`{"skills":[],"goal":null}   `))
	r.Header.Set("Content-Type", "application/json")
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("expected 200 with trailing whitespace, got %d %s", w.Code, w.Body.String())
	}
}

func TestNonObjectBodyRejected(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	// Non-object JSON bodies must be rejected with 400 invalid_json.
	cases := []struct {
		path string
		body string
	}{
		{path: "/api/profile", body: `null`},
		{path: "/api/profile", body: `[]`},
		{path: "/api/profile", body: `"x"`},
		{path: "/api/profile", body: `123`},
		{path: "/api/profile", body: `true`},
		{path: "/api/gap/overrides", body: `null`},
		{path: "/api/gap/overrides", body: `[]`},
	}
	for _, tc := range cases {
		r, _ := http.NewRequest("PUT", tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		r.Host = "127.0.0.1:8080"
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 400 || codeOf(t, w) != "invalid_json" {
			t.Fatalf("PUT %s body %q: expected 400 invalid_json, got %d %s", tc.path, tc.body, w.Code, w.Body.String())
		}
	}
}

func TestBodyLimitBoundary(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	// A body larger than 1 MiB must fail with 413 request_too_large.
	over := make([]byte, maxBodyBytes+10)
	for i := range over {
		over[i] = 'x'
	}
	body := `{"skills":[],"goal":null,"padding":"` + string(over) + `"}`
	r, _ := http.NewRequest("PUT", "/api/profile", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 413 || codeOf(t, w) != "request_too_large" {
		t.Fatalf("expected 413 request_too_large, got %d %s", w.Code, w.Body.String())
	}

	// A small valid body still passes.
	w = exec(mux, "PUT", "/api/profile", map[string]any{"skills": []any{}, "goal": nil})
	if w.Code != 200 {
		t.Fatalf("expected 200 for small body, got %d %s", w.Code, w.Body.String())
	}
}

func TestStaticIndex(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "GET", "/", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("expected html, got %s", w.Header().Get("Content-Type"))
	}
}

func setSpecProfile(t *testing.T, mux *http.ServeMux) {
	t.Helper()
	// Profile: JavaScript(7) Advanced. Goal target: Next.js(113).
	w := exec(mux, "PUT", "/api/profile", map[string]any{
		"skills": []any{
			map[string]any{"skillId": 7, "level": "Advanced", "years": 5, "note": ""},
		},
		"goal": map[string]any{
			"type":         "role",
			"description":  "Next.js",
			"targetSkills": []any{113},
		},
	})
	if w.Code != 200 {
		t.Fatalf("expected 200 setting spec profile, got %d %s", w.Code, w.Body.String())
	}
}

func TestPathGetNoGoal(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "GET", "/api/path", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if b["state"] != "no_goal" {
		t.Fatalf("expected no_goal, got %v", b["state"])
	}
	steps, _ := b["steps"].([]any)
	if len(steps) != 0 {
		t.Fatalf("expected no steps, got %d", len(steps))
	}
	if b["nextStepId"] != nil {
		t.Fatalf("expected null nextStepId, got %v", b["nextStepId"])
	}
}

func TestPathGetSpecExample(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	w := exec(mux, "GET", "/api/path", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if b["state"] != "in_progress" {
		t.Fatalf("expected in_progress, got %v", b["state"])
	}
	steps, _ := b["steps"].([]any)
	if len(steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(steps))
	}
	s0 := steps[0].(map[string]any)
	s1 := steps[1].(map[string]any)
	sk0 := s0["skill"].(map[string]any)
	sk1 := s1["skill"].(map[string]any)
	if int(sk0["id"].(float64)) != 33 || int(sk1["id"].(float64)) != 113 {
		t.Fatalf("expected order [33, 113], got %v %v", sk0["id"], sk1["id"])
	}
	if s0["role"] != "prerequisite" || s1["role"] != "target" {
		t.Fatalf("unexpected roles: %v %v", s0["role"], s1["role"])
	}
	if s0["studyFocus"] != "build" || s1["studyFocus"] != "foundation" {
		t.Fatalf("unexpected focus: %v %v", s0["studyFocus"], s1["studyFocus"])
	}
	if b["nextStepId"] != float64(33) {
		t.Fatalf("expected nextStepId 33, got %v", b["nextStepId"])
	}
	if b["completedCount"] != float64(0) || b["totalCount"] != float64(2) || b["percent"] != float64(0) {
		t.Fatalf("expected 0/2 0%%, got %v/%v %v%%", b["completedCount"], b["totalCount"], b["percent"])
	}
	// Path labels.
	p0, _ := s0["path"].([]any)
	p1, _ := s1["path"].([]any)
	if fmt.Sprint(p0) != "[JavaScript Node.js]" || fmt.Sprint(p1) != "[JavaScript Node.js Next.js]" {
		t.Fatalf("unexpected paths: %v %v", p0, p1)
	}
}

func TestPathGetComplete(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	// Complete Node.js(33) then Next.js(113).
	w := exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": true, "note": "done"})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	w = exec(mux, "GET", "/api/path", nil)
	b := bodyOf(t, w)
	if b["nextStepId"] != float64(113) || b["percent"] != float64(50) {
		t.Fatalf("expected next 113 50%%, got %v %v%%", b["nextStepId"], b["percent"])
	}

	w = exec(mux, "PUT", "/api/path/steps/113", map[string]any{"completed": true, "note": "done"})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	w = exec(mux, "GET", "/api/path", nil)
	b = bodyOf(t, w)
	if b["state"] != "complete" {
		t.Fatalf("expected complete, got %v", b["state"])
	}
	if b["percent"] != float64(100) || b["completedCount"] != float64(2) || b["totalCount"] != float64(2) {
		t.Fatalf("expected 2/2 100%%, got %v/%v %v%%", b["completedCount"], b["totalCount"], b["percent"])
	}
	if b["nextStepId"] != nil {
		t.Fatalf("expected null nextStepId at 100%%, got %v", b["nextStepId"])
	}
}

func TestPathStepPut(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	// Complete 33 with a trimmed note.
	w := exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": true, "note": "  finished  "})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if b["nextStepId"] != float64(113) || b["percent"] != float64(50) {
		t.Fatalf("expected next 113 50%%, got %v %v%%", b["nextStepId"], b["percent"])
	}

	// Unmark 33 with empty note -> entry removed, next back to 33.
	w = exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": false, "note": ""})
	if w.Code != 200 {
		t.Fatalf("expected 200 unmark, got %d %s", w.Code, w.Body.String())
	}
	b = bodyOf(t, w)
	if b["nextStepId"] != float64(33) || b["percent"] != float64(0) {
		t.Fatalf("expected next 33 0%%, got %v %v%%", b["nextStepId"], b["percent"])
	}
}

func TestPathStepPutOmitsNotePreserves(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	// Complete 33 with a note.
	w := exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": true, "note": "reviewed"})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}

	// Omit the note entirely: the existing note must be preserved.
	w = exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": true})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	w = exec(mux, "GET", "/api/path", nil)
	b := bodyOf(t, w)
	steps := b["steps"].([]any)
	s0 := steps[0].(map[string]any)
	if sk0 := s0["skill"].(map[string]any); int(sk0["id"].(float64)) != 33 {
		t.Fatalf("expected step 33 first, got %+v", s0)
	}
	if s0["note"] != "reviewed" {
		t.Fatalf("expected note preserved 'reviewed', got %v", s0["note"])
	}
}

func TestPathStepPutExplicitEmptyNoteClears(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	w := exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": true, "note": "reviewed"})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}

	// An explicit empty note clears it while keeping completed=true.
	w = exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": true, "note": ""})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	w = exec(mux, "GET", "/api/path", nil)
	b := bodyOf(t, w)
	steps := b["steps"].([]any)
	s0 := steps[0].(map[string]any)
	if sk0 := s0["skill"].(map[string]any); int(sk0["id"].(float64)) != 33 {
		t.Fatalf("expected step 33 first, got %+v", s0)
	}
	if s0["note"] != "" {
		t.Fatalf("expected note cleared '', got %v", s0["note"])
	}
}

func TestPathStepValidation(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	cases := []struct {
		name string
		id   int
		body map[string]any
		code string
		http int
	}{
		{"missing completed", 33, map[string]any{"note": "x"}, "invalid_step_payload", 400},
		{"inactive skill", 52, map[string]any{"completed": true}, "step_not_found", 404},
		{"over-long note", 33, map[string]any{"completed": true, "note": strings.Repeat("a", 281)}, "invalid_note", 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := exec(mux, "PUT", "/api/path/steps/"+itoa(tc.id), tc.body)
			if w.Code != tc.http || codeOf(t, w) != tc.code {
				t.Fatalf("expected %d %s, got %d %s", tc.http, tc.code, w.Code, codeOf(t, w))
			}
		})
	}
}

func TestPathStepNoGoal(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": true})
	if w.Code != 409 || codeOf(t, w) != "goal_required" {
		t.Fatalf("expected 409 goal_required, got %d %s", w.Code, codeOf(t, w))
	}
}

func TestPathStepBadID(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)
	w := exec(mux, "PUT", "/api/path/steps/abc", map[string]any{"completed": true})
	if w.Code != 400 || codeOf(t, w) != "invalid_skill_id" {
		t.Fatalf("expected 400 invalid_skill_id, got %d %s", w.Code, codeOf(t, w))
	}
}

func TestPathStepNonObjectAndTrailing(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	// Non-object bodies.
	for _, body := range []string{`null`, `[]`, `"x"`, `123`, `true`} {
		r, _ := http.NewRequest("PUT", "/api/path/steps/33", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Host = "127.0.0.1:8080"
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 400 || codeOf(t, w) != "invalid_json" {
			t.Fatalf("body %q: expected 400 invalid_json, got %d %s", body, w.Code, codeOf(t, w))
		}
	}

	// Trailing JSON.
	r, _ := http.NewRequest("PUT", "/api/path/steps/33", strings.NewReader(`{"completed":true}]`))
	r.Header.Set("Content-Type", "application/json")
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 400 || codeOf(t, w) != "invalid_json" {
		t.Fatalf("expected 400 invalid_json for trailing, got %d %s", w.Code, codeOf(t, w))
	}
}

func TestPathMethodNotAllowed(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "POST", "/api/path", nil)
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405, got %d %s", w.Code, codeOf(t, w))
	}
	w = exec(mux, "GET", "/api/path/steps/33", nil)
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405 for GET on step, got %d %s", w.Code, codeOf(t, w))
	}
	w = exec(mux, "GET", "/api/path/steps/33/notes", nil)
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405 for GET on step notes, got %d %s", w.Code, codeOf(t, w))
	}
	w = exec(mux, "PUT", "/api/path/steps/33/notes", map[string]any{"text": "x"})
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405 for PUT on step notes, got %d %s", w.Code, codeOf(t, w))
	}
}

func TestPathStepNotePost(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	// Add first note (trimmed).
	w := exec(mux, "POST", "/api/path/steps/33/notes", map[string]any{"text": "  first takeaway  "})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	steps := b["steps"].([]any)
	s0 := steps[0].(map[string]any)
	notes := s0["notes"].([]any)
	if len(notes) != 1 {
		t.Fatalf("expected 1 note, got %d", len(notes))
	}
	n0 := notes[0].(map[string]any)
	if n0["text"] != "first takeaway" {
		t.Fatalf("expected trimmed note 'first takeaway', got %v", n0["text"])
	}
	if _, err := time.Parse(time.RFC3339, n0["createdAt"].(string)); err != nil {
		t.Fatalf("expected valid RFC3339 createdAt, got %v: %v", n0["createdAt"], err)
	}
	if s0["note"] != "first takeaway" {
		t.Fatalf("expected step note 'first takeaway', got %v", s0["note"])
	}

	// Add second note -> newest-first.
	w = exec(mux, "POST", "/api/path/steps/33/notes", map[string]any{"text": "second takeaway"})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	b = bodyOf(t, w)
	steps = b["steps"].([]any)
	s0 = steps[0].(map[string]any)
	notes = s0["notes"].([]any)
	if len(notes) != 2 {
		t.Fatalf("expected 2 notes, got %d", len(notes))
	}
	if notes[0].(map[string]any)["text"] != "second takeaway" || notes[1].(map[string]any)["text"] != "first takeaway" {
		t.Fatalf("expected newest-first ordering, got %+v", notes)
	}

	// Toggling completion via PUT preserves timeline notes.
	w = exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": true, "note": "done"})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	w = exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": false, "note": ""})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	b = bodyOf(t, w)
	s0 = b["steps"].([]any)[0].(map[string]any)
	notes = s0["notes"].([]any)
	if len(notes) != 2 {
		t.Fatalf("expected 2 notes preserved after completion toggle, got %d", len(notes))
	}
}

func TestPathStepNoteValidation(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	// No goal -> 409 goal_required.
	w := exec(mux, "POST", "/api/path/steps/33/notes", map[string]any{"text": "hello"})
	if w.Code != 409 || codeOf(t, w) != "goal_required" {
		t.Fatalf("expected 409 goal_required, got %d %s", w.Code, w.Body.String())
	}

	setSpecProfile(t, mux)

	cases := []struct {
		name string
		path string
		body map[string]any
		code string
		http int
	}{
		{"blank note", "/api/path/steps/33/notes", map[string]any{"text": "   "}, "invalid_note", 400},
		{"missing text", "/api/path/steps/33/notes", map[string]any{}, "invalid_note", 400},
		{"over-long note", "/api/path/steps/33/notes", map[string]any{"text": strings.Repeat("a", 281)}, "invalid_note", 400},
		{"inactive skill", "/api/path/steps/52/notes", map[string]any{"text": "hello"}, "step_not_found", 404},
		{"bad skill id", "/api/path/steps/abc/notes", map[string]any{"text": "hello"}, "invalid_skill_id", 400},
		{"nested skill id", "/api/path/steps/1/2/notes", map[string]any{"text": "hello"}, "invalid_skill_id", 400},
		{"unknown field", "/api/path/steps/33/notes", map[string]any{"text": "hello", "extra": 1}, "invalid_json", 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := exec(mux, "POST", tc.path, tc.body)
			if w.Code != tc.http || codeOf(t, w) != tc.code {
				t.Fatalf("expected %d %s, got %d %s (%s)", tc.http, tc.code, w.Code, codeOf(t, w), w.Body.String())
			}
		})
	}

	// Non-object and trailing JSON rejected.
	r, _ := http.NewRequest("POST", "/api/path/steps/33/notes", strings.NewReader(`{"text":"hi"}]`))
	r.Header.Set("Content-Type", "application/json")
	r.Host = "127.0.0.1:8080"
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 400 || codeOf(t, w) != "invalid_json" {
		t.Fatalf("expected 400 invalid_json for trailing, got %d %s", w.Code, w.Body.String())
	}
}

func itoa(i int) string {
	return fmt.Sprintf("%d", i)
}

func TestBeginnerTargetEntersGapAndPathEndToEnd(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	// JavaScript(7) is a Beginner prerequisite of Node.js (partial, enters gap & path),
	// Node.js(33) is a Beginner target (enters gap & path),
	// Golang(52) is an Intermediate target (stays covered / excluded).
	w := exec(mux, "PUT", "/api/profile", map[string]any{
		"skills": []any{
			map[string]any{"skillId": 7, "level": "Beginner", "years": 1, "note": ""},
			map[string]any{"skillId": 33, "level": "Beginner", "years": 0, "note": ""},
			map[string]any{"skillId": 52, "level": "Intermediate", "years": 2, "note": ""},
		},
		"goal": map[string]any{
			"type":         "role",
			"description":  "Level up Node.js",
			"targetSkills": []any{33, 52},
		},
	})
	if w.Code != 200 {
		t.Fatalf("PUT /api/profile expected 200, got %d %s", w.Code, w.Body.String())
	}

	w = exec(mux, "GET", "/api/gap", nil)
	if w.Code != 200 {
		t.Fatalf("GET /api/gap expected 200, got %d %s", w.Code, w.Body.String())
	}
	gb := bodyOf(t, w)
	if got := idsOf(gb["automatic"].([]any)); !sliceEq(got, []int{7, 33}) {
		t.Fatalf("expected automatic [7 33], got %v", got)
	}
	if got := idsOf(gb["effective"].([]any)); !sliceEq(got, []int{7, 33}) {
		t.Fatalf("expected effective [7 33], got %v", got)
	}

	w = exec(mux, "GET", "/api/path", nil)
	if w.Code != 200 {
		t.Fatalf("GET /api/path expected 200, got %d %s", w.Code, w.Body.String())
	}
	pb := bodyOf(t, w)
	if pb["state"] != "in_progress" {
		t.Fatalf("expected state in_progress, got %v", pb["state"])
	}
	steps := pb["steps"].([]any)
	if len(steps) != 2 {
		t.Fatalf("expected 2 steps, got %d (%v)", len(steps), steps)
	}
	s0 := steps[0].(map[string]any)
	skill := s0["skill"].(map[string]any)
	if int(skill["id"].(float64)) != 7 || s0["role"] != "prerequisite" {
		t.Fatalf("expected step 7 with role prerequisite, got %+v", s0)
	}
	s1 := steps[1].(map[string]any)
	skill = s1["skill"].(map[string]any)
	if int(skill["id"].(float64)) != 33 || s1["role"] != "target" {
		t.Fatalf("expected step 33 with role target, got %+v", s1)
	}
}

func TestPathStepPromoteOK(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	// Complete step 33 (Node.js) so it becomes promotable.
	w := exec(mux, "PUT", "/api/path/steps/33", map[string]any{"completed": true, "note": "done"})
	if w.Code != 200 {
		t.Fatalf("expected 200 completing step, got %d %s", w.Code, w.Body.String())
	}

	w = exec(mux, "POST", "/api/path/steps/33/promote", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d %s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if _, ok := b["profile"]; !ok {
		t.Fatal("expected profile key in response")
	}
	if _, ok := b["gap"]; !ok {
		t.Fatal("expected gap key in response")
	}
	if _, ok := b["path"]; !ok {
		t.Fatal("expected path key in response")
	}
	prof := b["profile"].(map[string]any)
	skills := prof["skills"].([]any)
	var found33 bool
	for _, s := range skills {
		m := s.(map[string]any)
		if int(m["skillId"].(float64)) == 33 {
			found33 = true
			if m["level"] != "Intermediate" {
				t.Fatalf("expected promoted level Intermediate, got %v", m["level"])
			}
		}
	}
	if !found33 {
		t.Fatal("expected skill 33 in promoted profile")
	}
	gap := b["gap"].(map[string]any)
	for _, k := range []string{"automatic", "added", "removed", "effective"} {
		if _, ok := gap[k]; !ok {
			t.Fatalf("expected gap.%s key", k)
		}
	}
}

func TestPathStepPromoteErrors(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)

	cases := []struct {
		name  string
		setup func()
		id    int
		code  string
		http  int
	}{
		{"goal_required", func() {}, 33, "goal_required", 409},
		{"step_not_found", func() {
			setSpecProfile(t, mux)
		}, 52, "step_not_found", 404},
		{"step_not_completed", func() {
			setSpecProfile(t, mux)
		}, 113, "step_not_completed", 409},
		{"already_promoted", func() {
			// Own Node.js(33) at Intermediate with goal target Next.js(113). The
			// level guard runs before the step guards, so no completion is needed.
			w := exec(mux, "PUT", "/api/profile", map[string]any{
				"skills": []any{map[string]any{"skillId": 33, "level": "Intermediate", "years": 1, "note": ""}},
				"goal":   map[string]any{"type": "role", "description": "x", "targetSkills": []any{113}},
			})
			if w.Code != 200 {
				t.Fatalf("setup profile: %d %s", w.Code, w.Body.String())
			}
		}, 33, "already_promoted", 409},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			w := exec(mux, "POST", "/api/path/steps/"+itoa(tc.id)+"/promote", nil)
			if w.Code != tc.http || codeOf(t, w) != tc.code {
				t.Fatalf("expected %d %s, got %d %s", tc.http, tc.code, w.Code, codeOf(t, w))
			}
		})
	}
}

func TestPathStepPromoteMethodNotAllowed(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	setSpecProfile(t, mux)

	w := exec(mux, "GET", "/api/path/steps/33/promote", nil)
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405 method_not_allowed, got %d %s", w.Code, codeOf(t, w))
	}
	w = exec(mux, "PUT", "/api/path/steps/33/promote", nil)
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405 method_not_allowed, got %d %s", w.Code, codeOf(t, w))
	}
	w = exec(mux, "DELETE", "/api/path/steps/33/promote", nil)
	if w.Code != 405 || codeOf(t, w) != "method_not_allowed" {
		t.Fatalf("expected 405 method_not_allowed, got %d %s", w.Code, codeOf(t, w))
	}
}

func TestSecurityHeadersNormalResponse(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "GET", "/api/taxonomy", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options: nosniff, got %q", got)
	}
	if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options: DENY, got %q", got)
	}
	if got := w.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("expected Referrer-Policy: no-referrer, got %q", got)
	}
	csp := w.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("expected Content-Security-Policy header")
	}
	for _, want := range []string{
		"default-src 'self'",
		"script-src 'self' https://unpkg.com 'unsafe-eval'",
		"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
		"img-src 'self' data:",
		"font-src 'self' https://fonts.gstatic.com",
		"connect-src 'self'",
		"frame-ancestors 'none'",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
	} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP missing %q, got %q", want, csp)
		}
	}
	// 'unsafe-inline' must NOT appear in script-src (the inline onload hook moved to app.js).
	// It may legitimately appear in style-src, so scope the check to the script-src directive.
	scriptSrc := ""
	if i := strings.Index(csp, "script-src"); i >= 0 {
		if j := strings.Index(csp[i:], ";"); j >= 0 {
			scriptSrc = csp[i : i+j]
		} else {
			scriptSrc = csp[i:]
		}
	}
	if strings.Contains(scriptSrc, "'unsafe-inline'") {
		t.Fatalf("script-src must not contain 'unsafe-inline', got %q", csp)
	}
}

func TestSecurityHeadersErrorResponse(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax, nil)
	w := exec(mux, "GET", "/api/nope", nil)
	if w.Code != 404 {
		t.Fatalf("expected 404, got %d", w.Code)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options: nosniff on error, got %q", got)
	}
	if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options: DENY on error, got %q", got)
	}
	if got := w.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("expected Referrer-Policy: no-referrer on error, got %q", got)
	}
	csp := w.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("expected Content-Security-Policy header on error")
	}
	if !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("CSP missing frame-ancestors 'none' on error, got %q", csp)
	}
}

// apiConfigBody returns a valid gemini config body used by the guard tests.
func apiConfigBody() string {
	return `{"provider":"gemini","apiKey":"k","model":"m"}`
}

func putAgentConfig(mux *http.ServeMux, extra map[string]string) *httptest.ResponseRecorder {
	req, _ := http.NewRequest("PUT", "/api/agent/config", strings.NewReader(apiConfigBody()))
	req.Header.Set("Content-Type", "application/json")
	req.Host = "127.0.0.1:8080"
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

func TestHostOriginGuardCrossSiteRejected(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	w := putAgentConfig(mux, map[string]string{"Sec-Fetch-Site": "cross-site"})
	if w.Code != 403 {
		t.Fatalf("expected 403 for cross-site, got %d %s", w.Code, w.Body.String())
	}
	if codeOf(t, w) != "forbidden" {
		t.Fatalf("expected forbidden code, got %s", codeOf(t, w))
	}
}

func TestHostOriginGuardSameSiteRejected(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	w := putAgentConfig(mux, map[string]string{"Sec-Fetch-Site": "same-site"})
	if w.Code != 403 {
		t.Fatalf("expected 403 for same-site, got %d %s", w.Code, w.Body.String())
	}
	if codeOf(t, w) != "forbidden" {
		t.Fatalf("expected forbidden code, got %s", codeOf(t, w))
	}
}

func TestHostOriginGuardForeignOriginRejected(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	w := putAgentConfig(mux, map[string]string{"Origin": "https://evil.com"})
	if w.Code != 403 {
		t.Fatalf("expected 403 for foreign Origin, got %d %s", w.Code, w.Body.String())
	}
	if codeOf(t, w) != "forbidden" {
		t.Fatalf("expected forbidden code, got %s", codeOf(t, w))
	}
}

func TestHostOriginGuardNullOriginRejected(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	w := putAgentConfig(mux, map[string]string{"Origin": "null"})
	if w.Code != 403 {
		t.Fatalf("expected 403 for Origin: null, got %d %s", w.Code, w.Body.String())
	}
	if codeOf(t, w) != "forbidden" {
		t.Fatalf("expected forbidden code, got %s", codeOf(t, w))
	}
}

func TestHostOriginGuardForeignHostRejected(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	req, _ := http.NewRequest("PUT", "/api/agent/config", strings.NewReader(apiConfigBody()))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	req.Host = "attacker.com:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("expected 403 for foreign Host, got %d %s", w.Code, w.Body.String())
	}
	if codeOf(t, w) != "forbidden" {
		t.Fatalf("expected forbidden code, got %s", codeOf(t, w))
	}
}

func TestHostOriginGuardLoopbackSameOriginAllowed(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	w := putAgentConfig(mux, map[string]string{"Origin": "http://127.0.0.1:8080"})
	if w.Code == 403 {
		t.Fatalf("expected loopback same-origin to be allowed, got 403 %s", w.Body.String())
	}
	if w.Code != 200 {
		t.Fatalf("expected 200 for allowed same-origin, got %d %s", w.Code, w.Body.String())
	}
}

func TestHostOriginGuardAbsentOriginAllowed(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	w := putAgentConfig(mux, nil)
	if w.Code == 403 {
		t.Fatalf("expected absent Origin/Sec-Fetch-Site to be allowed, got 403 %s", w.Body.String())
	}
	if w.Code != 200 {
		t.Fatalf("expected 200 for allowed CLI-style request, got %d %s", w.Code, w.Body.String())
	}
}

func TestHostOriginGuardGetForeignHostRejected(t *testing.T) {
	svc, tax, _ := newAgentTestSuite(t)
	mux := New(svc, tax, nil)
	req, _ := http.NewRequest("GET", "/api/profile", nil)
	req.Host = "attacker.com:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("expected 403 for GET with foreign Host, got %d %s", w.Code, w.Body.String())
	}
	if codeOf(t, w) != "forbidden" {
		t.Fatalf("expected forbidden code, got %s", codeOf(t, w))
	}
}

func TestHostOriginGuardIPv6LoopbackHostAllowed(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	// req() sets a loopback Host and Content-Type; override the Host to IPv6.
	r := req("GET", "/api/taxonomy", nil)
	r.Host = "[::1]:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code == 403 {
		t.Fatalf("expected IPv6 loopback Host to be allowed, got 403 %s", w.Body.String())
	}
	if w.Code != 200 {
		t.Fatalf("expected 200 for IPv6 loopback Host, got %d %s", w.Code, w.Body.String())
	}
}

func TestHostOriginGuardIPv6LoopbackOriginAllowed(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	req, _ := http.NewRequest("PUT", "/api/agent/config", strings.NewReader(apiConfigBody()))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://[::1]:8080")
	req.Host = "[::1]:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code == 403 {
		t.Fatalf("expected IPv6 loopback Origin to be allowed, got 403 %s", w.Body.String())
	}
	if w.Code != 200 {
		t.Fatalf("expected 200 for IPv6 loopback Origin, got %d %s", w.Code, w.Body.String())
	}
}

// TestAgentHandlerMethodNotAllowed covers the method guards on the agent
// endpoints (handleAgentStatus, handleAgentConfig, handleAgentPlan,
// handleAgentSuggest, handleAgentReplan). Only the documented methods succeed;
// everything else returns 405 method_not_allowed.
func TestAgentHandlerMethodNotAllowed(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)

	cases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"PUT on status", http.MethodPut, "/api/agent/status", nil},
		{"DELETE on status", http.MethodDelete, "/api/agent/status", nil},
		{"POST on status", http.MethodPost, "/api/agent/status", nil},
		{"GET on config", http.MethodGet, "/api/agent/config", nil},
		{"POST on config", http.MethodPost, "/api/agent/config", nil},
		{"GET on plan", http.MethodGet, "/api/agent/plan", nil},
		{"PUT on plan", http.MethodPut, "/api/agent/plan", nil},
		{"DELETE on plan", http.MethodDelete, "/api/agent/plan", nil},
		{"GET on suggest-skills", http.MethodGet, "/api/agent/suggest-skills", nil},
		{"PUT on suggest-skills", http.MethodPut, "/api/agent/suggest-skills", nil},
		{"DELETE on suggest-skills", http.MethodDelete, "/api/agent/suggest-skills", nil},
		{"GET on replan", http.MethodGet, "/api/agent/replan", nil},
		{"PUT on replan", http.MethodPut, "/api/agent/replan", nil},
		{"DELETE on replan", http.MethodDelete, "/api/agent/replan", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := exec(mux, tc.method, tc.path, tc.body)
			if w.Code != http.StatusMethodNotAllowed || codeOf(t, w) != "method_not_allowed" {
				t.Fatalf("expected 405 method_not_allowed, got %d %s", w.Code, w.Body.String())
			}
		})
	}
}
