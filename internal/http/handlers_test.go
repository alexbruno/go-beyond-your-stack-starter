package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	mux := New(svc, tax)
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
	mux := New(svc, tax)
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
	mux := New(svc, tax)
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
	mux := New(svc, tax)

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
	mux := New(svc, tax)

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
	mux := New(svc, tax)

	r, _ := http.NewRequest("PUT", "/api/profile", strings.NewReader("{not json"))
	r.Header.Set("Content-Type", "application/json")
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
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 415 || codeOf(t, w) != "unsupported_media_type" {
		t.Fatalf("expected 415, got %d %s", w.Code, w.Body.String())
	}
}

func TestMethodAndNotFound(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax)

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

func TestGapAndOverrides(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax)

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
	mux := New(svc, tax)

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
	mux := New(svc, tax)

	cases := []string{
		`{"skills":[],"goal":null}]`,
		`{"skills":[],"goal":null} }`,
		`{"skills":[],"goal":null}trailing`,
		`{"skills":[],"goal":null}"extra"`,
	}
	for _, body := range cases {
		r, _ := http.NewRequest("PUT", "/api/profile", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 400 || codeOf(t, w) != "invalid_json" {
			t.Fatalf("body %q: expected 400 invalid_json, got %d %s", body, w.Code, w.Body.String())
		}
	}
}

func TestTrailingWhitespaceAccepted(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax)

	r, _ := http.NewRequest("PUT", "/api/profile", strings.NewReader(`{"skills":[],"goal":null}   `))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("expected 200 with trailing whitespace, got %d %s", w.Code, w.Body.String())
	}
}

func TestNonObjectBodyRejected(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax)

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
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 400 || codeOf(t, w) != "invalid_json" {
			t.Fatalf("PUT %s body %q: expected 400 invalid_json, got %d %s", tc.path, tc.body, w.Code, w.Body.String())
		}
	}
}

func TestBodyLimitBoundary(t *testing.T) {
	svc, tax := newTestSuite(t)
	mux := New(svc, tax)

	// A body larger than 1 MiB must fail with 413 request_too_large.
	over := make([]byte, maxBodyBytes+10)
	for i := range over {
		over[i] = 'x'
	}
	body := `{"skills":[],"goal":null,"padding":"` + string(over) + `"}`
	r, _ := http.NewRequest("PUT", "/api/profile", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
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
	mux := New(svc, tax)
	w := exec(mux, "GET", "/", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("expected html, got %s", w.Header().Get("Content-Type"))
	}
}
