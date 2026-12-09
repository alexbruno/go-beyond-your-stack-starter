package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/agent"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/service"
)

const (
	maxBodyBytes = 1 << 20 // 1 MiB

	// csp is the baseline Content-Security-Policy applied to every response.
	// style-src keeps 'unsafe-inline' because the inline <style> block and the
	// @jsweb/ui :style binding require inline styles.
	// script-src includes 'unsafe-eval' for the pinned @jsweb/ui@1.3.4 expression
	// compiler, which builds :text/:style bindings with new Function and is blocked
	// by CSP as eval. It is scoped to the pinned unpkg source; 'unsafe-inline' is
	// deliberately NOT in script-src; the inline onload hook was moved to app.js.
	csp = "default-src 'self'; script-src 'self' https://unpkg.com 'unsafe-eval'; " +
		"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
		"img-src 'self' data:; font-src 'self' https://fonts.gstatic.com; " +
		"connect-src 'self'; frame-ancestors 'none'; object-src 'none'; " +
		"base-uri 'self'; form-action 'self'"

	// loopbackHost1/2/3 are the Host hostnames the loopback-bound server trusts.
	// The port is NOT part of the trust decision: the server only ever binds
	// loopback, so any port on 127.0.0.1/localhost/[::1] is local. IPv6 is stored
	// without brackets because hostAllowed strips surrounding brackets before
	// comparison.
	loopbackHost1 = "127.0.0.1"
	loopbackHost2 = "localhost"
	loopbackHost3 = "::1"
)

// browserURL renders ln.Addr() as a clickable http URL for the startup log.
// Loopback hosts (including "" and 0.0.0.0) are normalized to "localhost" so
// Linux terminals recognize http://localhost:<port> on Ctrl+Click; any other
// host (LAN IP, public IPv6) is preserved.
func browserURL(addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "http://" + addr.String()
	}
	loopback := map[string]bool{
		"":          true,
		"0.0.0.0":   true,
		"::":        true,
		"[::]":      true,
		"127.0.0.1": true,
		"::1":       true,
		"[::1]":     true,
		"localhost": true,
	}[host]
	if loopback {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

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

	// AI agent routes.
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

// Write marks the response as written (status 200 when no explicit
// WriteHeader was called) so a handler that writes a body without an explicit
// WriteHeader still counts as "wrote" for panic recovery.
func (r *statusRecorder) Write(p []byte) (int, error) {
	if !r.wrote {
		r.status = http.StatusOK
		r.wrote = true
	}
	return r.ResponseWriter.Write(p)
}

func withMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()

		// Panic recovery: rec is declared before the deferred recover so the
		// defer can inspect rec.wrote.
		defer func() {
			if p := recover(); p != nil {
				log.Printf("panic: %v\n%s", p, debug.Stack())
				if !rec.wrote {
					writeInternal(rec, r, fmt.Errorf("panic: %v", p))
				}
			}
		}()

		// Baseline security headers on every response, including error responses,
		// so 413/415/403/404/405 carry them. Set before reading the body.
		setSecurityHeaders(rec)

		// Host/Origin/Sec-Fetch-Site guard for the /api/ surface.
		// The server is loopback-bound (D4), so a foreign Host or cross-site
		// mutating request is rejected with 403 before the body is processed.
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if !hostAllowed(r) {
				writeError(rec, "forbidden", "request blocked by Host allowlist")
				logRequest(r, rec.status, time.Since(start))
				return
			}
			if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete {
				if !mutationOriginAllowed(r) {
					writeError(rec, "forbidden", "request blocked by Origin/Sec-Fetch-Site guard")
					logRequest(r, rec.status, time.Since(start))
					return
				}
			}
		}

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

		// Content-Type check for non-empty bodies. mime.ParseMediaType handles
		// case and parameters (e.g. "; charset=utf-8") per RFC 2045 and rejects
		// malformed headers; only the exact "application/json" media type passes.
		if len(body) > 0 {
			mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mediaType != "application/json" {
				writeError(rec, "unsupported_media_type", "Content-Type must be application/json")
				logRequest(r, rec.status, time.Since(start))
				return
			}
		}

		next(rec, r)
		logRequest(r, rec.status, time.Since(start))
	}
}

// setSecurityHeaders applies baseline browser-security headers to every response.
func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", csp)
}

// hostAllowed reports whether the Host hostname is loopback (127.0.0.1,
// localhost, or [::1]). The port is not part of the trust decision because the
// server is loopback-bound (D4); only the hostname matters. net.SplitHostPort
// is used with a fallback for requests that carry no port.
func hostAllowed(r *http.Request) bool {
	host := r.Host
	if host == "" {
		return false
	}
	hostname, _, err := net.SplitHostPort(host)
	if err != nil {
		// No port present (e.g. curl without a port); treat the whole value as
		// the hostname and compare it directly.
		hostname = host
	}
	return isLoopbackHostname(hostname)
}

// isLoopbackHostname compares a hostname against the trusted loopback set
// case-insensitively (strings.EqualFold) so "127.0.0.1", "127.0.0.1", and
// "LOCALHOST" all match. IPv6 loopback may arrive with or without surrounding
// brackets ("[::1]" vs "::1"), so brackets are stripped before comparison.
func isLoopbackHostname(hostname string) bool {
	hostname = strings.Trim(hostname, "[]")
	return strings.EqualFold(hostname, loopbackHost1) ||
		strings.EqualFold(hostname, loopbackHost2) ||
		strings.EqualFold(hostname, loopbackHost3)
}

// mutationOriginAllowed reports whether a mutating /api/ request passes the
// Origin/Sec-Fetch-Site guard. It rejects:
//   - Sec-Fetch-Site of cross-site or same-site,
//   - an Origin header whose hostname is not loopback (including "null"),
//
// and allows requests with neither Origin nor Sec-Fetch-Site (curl/CLI)
// when Host is loopback (already checked by hostAllowed).
func mutationOriginAllowed(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	if site == "cross-site" || site == "same-site" {
		return false
	}

	origin := r.Header.Get("Origin")
	if origin == "" {
		// No Origin and no (rejected) Sec-Fetch-Site: curl/CLI-style request.
		return true
	}

	u, err := url.Parse(origin)
	if err != nil {
		// Unparseable Origin, including "null", is rejected.
		return false
	}
	if u.Hostname() == "" {
		// "origin: null" or an opaque origin has no hostname -> reject.
		return false
	}
	return isLoopbackHostname(u.Hostname())
}

func logRequest(r *http.Request, status int, duration time.Duration) {
	log.Printf("%s %s %d %s", r.Method, r.URL.Path, status, duration)
}

// handleNotFoundAPI returns coded 404 for unknown API paths.
func handleNotFoundAPI(w http.ResponseWriter, r *http.Request) {
	writeError(w, "not_found", "unknown path")
}

// Run starts the HTTP server, listens on addr, and shuts down gracefully on
// ctx.Done(). It waits for srv.Shutdown to finish (5s timeout) before
// returning, and returns a shutdown error if one occurred.
func Run(ctx context.Context, addr string, handler http.Handler) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	return serve(ctx, ln, handler)
}

// serve runs the http.Server on ln and shuts down gracefully when ctx is
// cancelled. It blocks until Serve returns and Shutdown completes.
func serve(ctx context.Context, ln net.Listener, handler http.Handler) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		// Must exceed the 20s AI provider timeout so deterministic fallback responses are never severed mid-flight.
		WriteTimeout: 35 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	shutdownDone := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		shutdownDone <- srv.Shutdown(shutdownCtx)
	}()

	log.Printf("listening on %s", browserURL(ln.Addr()))
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// Wait for Shutdown to finish and surface its error.
	return <-shutdownDone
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
