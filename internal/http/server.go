package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/agent"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/service"
)

const (
	maxBodyBytes = 1 << 20 // 1 MiB
)

// New builds the mux with all routes and middleware.
func New(svc *service.Service, tax *domain.Taxonomy, agentSvc *agent.Service) *http.ServeMux {
	h := &handlers{svc: svc, tax: tax, agentSvc: agentSvc}
	mux := http.NewServeMux()

	mux.HandleFunc("/api/taxonomy", withMiddleware(h.handleTaxonomy))
	mux.HandleFunc("/api/profile", withMiddleware(h.handleProfile))
	mux.HandleFunc("/api/gap", withMiddleware(h.handleGap))
	mux.HandleFunc("/api/gap/overrides", withMiddleware(h.handleGapOverrides))
	mux.HandleFunc("/api/path", withMiddleware(h.handlePath))
	mux.HandleFunc("/api/path/steps/", withMiddleware(h.handleStep))

	// Agent (B3) routes.
	mux.HandleFunc("/api/agent/status", withMiddleware(h.handleAgentStatus))
	mux.HandleFunc("/api/agent/config", withMiddleware(h.handleAgentConfig))
	mux.HandleFunc("/api/agent/plan", withMiddleware(h.handleAgentPlan))
	mux.HandleFunc("/api/agent/suggest-skills", withMiddleware(h.handleAgentSuggest))
	mux.HandleFunc("/api/agent/replan", withMiddleware(h.handleAgentReplan))

	// Unknown API paths => coded 404.
	mux.HandleFunc("/api/", withMiddleware(handleNotFoundAPI))

	// Embedded static UI.
	mux.HandleFunc("/", withMiddleware(h.handleStatic))

	return mux
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.wrote = true
	r.ResponseWriter.WriteHeader(code)
}

func withMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Panic recovery.
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				writeInternal(w)
			}
		}()

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()

		// Body limit: read the whole body capped at 1 MiB. Exactly 1 MiB passes;
		// anything larger fails with 413.
		limited := http.MaxBytesReader(rec, r.Body, maxBodyBytes)
		body, err := io.ReadAll(limited)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeError(rec, "request_too_large", "request body exceeds 1 MiB")
				logRequest(r, rec.status, time.Since(start))
				return
			}
			writeError(rec, "invalid_json", "could not read request body")
			logRequest(r, rec.status, time.Since(start))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		// Content-Type check for non-empty bodies (media-type prefix match).
		if len(body) > 0 && !hasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeError(rec, "unsupported_media_type", "Content-Type must be application/json")
			logRequest(r, rec.status, time.Since(start))
			return
		}

		next(rec, r)
		logRequest(r, rec.status, time.Since(start))
	}
}

func hasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

func logRequest(r *http.Request, status int, duration time.Duration) {
	log.Printf("%s %s %d %s", r.Method, r.URL.Path, status, duration)
}

// handleNotFoundAPI returns coded 404 for unknown API paths.
func handleNotFoundAPI(w http.ResponseWriter, r *http.Request) {
	writeError(w, "not_found", "unknown path")
}

// Run starts the HTTP server and shuts down gracefully on SIGINT/SIGTERM.
func Run(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		// Must exceed the 20s AI provider timeout so deterministic fallback responses are never severed mid-flight.
		WriteTimeout: 35 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()

	log.Printf("listening on %s", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// SignalContext returns a context cancelled on SIGINT/SIGTERM.
func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
}

// MustReadJSON decodes a JSON body, rejecting unknown fields and trailing data.
// After decoding the target value, a second Decode into an empty struct must
// return io.EOF; anything else means trailing bytes (e.g. "]", "}", garbage).
// All request bodies are JSON objects per SPEC §9, so a body that does not
// start with "{" (e.g. null, [], "x", 123) is rejected as invalid_json.
func MustReadJSON(data []byte, v any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return io.ErrUnexpectedEOF
	}
	dec := json.NewDecoder(io.NopCloser(bytes.NewReader(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return err
	}
	var empty struct{}
	if err := dec.Decode(&empty); err != io.EOF {
		return io.ErrUnexpectedEOF
	}
	return nil
}
