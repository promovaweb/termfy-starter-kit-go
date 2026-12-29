// HTTP server wiring for the web mode (`serve`).
//
// Routing order: /healthz, OAuth 2.1 endpoints and discovery documents,
// /mcp (Streamable HTTP), /api/v1, CORS preflight, and finally the embedded
// web app (or placeholder page). Every response receives the security
// headers; access logs go to stderr with method, path, status, duration and
// auth=<reason> on 401, never query strings, cookies or tokens.
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
)

// Options configures NewContext, NewHandler and Start. Absent values come from
// settings.toml.
type Options struct {
	Host         string
	HasHost      bool
	Port         int
	HasPort      bool
	PublicURL    string
	HasPublicURL bool
	// WebFS provides the static web app assets. When nil and DisableWeb is
	// false, the React build embedded by internal/web is served.
	WebFS      fs.FS
	DisableWeb bool
	// Providers supplies About, Doctor, SkillText and ServerStatus for MCP and /api/v1.
	Providers mcpserver.Providers
	// Log receives access log lines. Nil defaults to os.Stderr; set DisableLog to silence.
	Log        io.Writer
	DisableLog bool
	// OAuthResolver optionally overrides the CIMD resolver (tests).
	OAuthResolver *auth.CIMDResolver
}

// Running is a live HTTP server started by Start.
type Running struct {
	Ctx     *Context
	Server  *http.Server
	closeFn func() error
	done    chan error
}

// Stop gracefully shuts down the server and closes the in-process MCP bridge.
func (r *Running) Stop(ctx context.Context) error {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}
	err := r.Server.Shutdown(ctx)
	if r.closeFn != nil {
		_ = r.closeFn()
	}
	return err
}

// NewContext builds a Context from settings.toml and command-line overrides.
func NewContext(opts Options) (*Context, error) {
	settings, err := config.ReadSettings()
	if err != nil {
		return nil, err
	}
	host := settingString(settings, "server.host", "127.0.0.1")
	if opts.HasHost {
		host = opts.Host
	}
	port := settingInt(settings, "server.port", config.DefaultServerPort())
	if opts.HasPort {
		port = opts.Port
	}
	if port < 0 || port > 65535 {
		return nil, app.ErrServer(fmt.Sprintf("Invalid port: %d.", port))
	}
	configured := settingString(settings, "server.public_url", "")
	if opts.HasPublicURL {
		configured = opts.PublicURL
	}
	normalized, err := config.NormalizePublicURL(configured)
	if err != nil {
		return nil, app.ErrServer(err.Error())
	}
	locked := opts.HasPublicURL && normalized != ""
	publicURL := normalized
	if publicURL == "" {
		publicURL = LocalBaseURL(host, port)
	}
	origins := map[string]bool{}
	for _, part := range strings.Split(settingString(settings, "server.allowed_origins", ""), ",") {
		o := strings.TrimRight(strings.TrimSpace(part), "/")
		if o != "" {
			origins[o] = true
		}
	}
	return &Context{
		host:            host,
		port:            port,
		publicURL:       publicURL,
		mcpURL:          publicURL + "/mcp",
		publicURLLocked: locked,
		allowedOrigins:  origins,
		trustProxy:      settingBool(settings, "server.trust_proxy", false),
		startedAt:       auth.NowISO(),
		secure:          strings.HasPrefix(publicURL, "https://"),
	}, nil
}

const consentPath = "/oauth/consent"

func isBackendPath(p string) bool {
	return p == "/healthz" ||
		p == "/mcp" || strings.HasPrefix(p, "/mcp/") ||
		p == "/api" || strings.HasPrefix(p, "/api/") ||
		(strings.HasPrefix(p, "/oauth/") && p != consentPath) ||
		strings.HasPrefix(p, "/.well-known/")
}

func sanitizeLogPath(p string) string {
	for i := 0; i < len(p); i++ {
		if p[i] < 0x20 || p[i] == 0x7f {
			var sb strings.Builder
			sb.Grow(len(p))
			for j := 0; j < len(p); j++ {
				b := p[j]
				if b < 0x20 || b == 0x7f {
					fmt.Fprintf(&sb, "\\x%02x", b)
				} else {
					sb.WriteByte(b)
				}
			}
			return sb.String()
		}
	}
	return p
}

func settingsSignature() string {
	info, err := os.Stat(config.SettingsPath())
	if err != nil {
		return "missing"
	}
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.wroteHeader {
		return
	}
	ApplySecurityHeaders(s.Header())
	s.status = code
	s.wroteHeader = true
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if !s.wroteHeader {
		s.WriteHeader(http.StatusOK)
	}
	return s.ResponseWriter.Write(b)
}

// NewHandler constructs the full http.Handler for ctx and opts, along with
// a cleanup function that closes the in-process MCP bridge. Useful for
// httptest-based unit tests without opening a TCP port.
func NewHandler(ctx *Context, opts Options) (http.Handler, func() error, error) {
	providers := opts.Providers
	if providers.ServerStatus == nil {
		providers.ServerStatus = func(c context.Context) (any, error) {
			return Status(c, 0)
		}
	}
	if providers.About == nil {
		providers.About = func() any { return About() }
	}

	var web *EmbeddedWeb
	if !opts.DisableWeb {
		var err error
		if opts.WebFS != nil {
			web, err = NewEmbeddedWeb(opts.WebFS)
		} else {
			web, err = defaultEmbeddedWeb()
		}
		if err != nil {
			return nil, nil, err
		}
	}

	bridge := NewToolBridge(providers)
	streamHandler := newMCPStreamHandler(providers, bridge)
	limiters := newAPILimiters()
	oauthHandler := auth.OAuthRoutes(auth.OAuthContext{
		PublicURLFunc: ctx.PublicURL,
		SessionUser:   SessionUser,
		ClientAddress: func(r *http.Request) string { return ClientAddress(r, ctx) },
		TrustProxy:    ctx.TrustProxy(),
		Resolver:      opts.OAuthResolver,
	})

	var sigMu sync.Mutex
	lastSig := settingsSignature()
	syncPublicURL := func() {
		if ctx.PublicURLLocked() {
			return
		}
		sig := settingsSignature()
		sigMu.Lock()
		if sig == lastSig {
			sigMu.Unlock()
			return
		}
		lastSig = sig
		sigMu.Unlock()
		settings, err := config.ReadSettings()
		if err != nil {
			return
		}
		_ = ctx.ApplyPublicURL(settingString(settings, "server.public_url", ""))
	}

	logWriter := opts.Log
	if logWriter == nil && !opts.DisableLog {
		logWriter = os.Stderr
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		syncPublicURL()
		started := time.Now()
		r, holder := withAuthFailureHolder(r)
		r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBodyBytes)
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		defer func() {
			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			if logWriter != nil {
				suffix := ""
				if rec.status == http.StatusUnauthorized && holder.reason != "" {
					suffix = " auth=" + string(holder.reason)
				}
				line := fmt.Sprintf("%s %s %s %d %dms%s\n",
					auth.NowISO(), r.Method, sanitizeLogPath(r.URL.Path), rec.status, time.Since(started).Milliseconds(), suffix)
				_, _ = io.WriteString(logWriter, line)
			}
		}()

		switch {
		case r.URL.Path == "/healthz":
			m := app.GetManifest()
			WriteJSON(rec, http.StatusOK, map[string]any{"ok": true, "name": m.Bin, "version": m.Version})
		case oauthHandler(rec, r):
			// Handled by OAuth 2.1 routes.
		case HandleMCP(rec, r, ctx, bridge, streamHandler):
			// Handled by Streamable HTTP MCP.
		case HandleAPI(rec, r, ctx, ClientAddress(r, ctx), bridge, providers, limiters):
			// Handled by /api/v1.
		case r.Method == http.MethodOptions:
			WriteNoContent(rec, CORSHeaders(r, ctx))
		case web != nil && !isBackendPath(r.URL.Path) && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			if !web.ServeAsset(rec, r) {
				web.ServeIndex(rec, r)
			}
		default:
			WriteJSON(rec, http.StatusNotFound, APIErrorBody{
				Error: APIErrorDetail{
					Code:    "not_found",
					Message: fmt.Sprintf("No route for %s %s.", r.Method, r.URL.Path),
				},
			})
		}
	})

	return handler, bridge.Close, nil
}

// Start binds the TCP listener and starts serving HTTP requests. Port
// conflicts and invalid addresses return *app.Error with ExitServer.
func Start(opts Options) (*Running, error) {
	ctx, err := NewContext(opts)
	if err != nil {
		return nil, err
	}
	handler, closeBridge, err := NewHandler(ctx, opts)
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(ctx.Host(), fmt.Sprintf("%d", ctx.Port()))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		_ = closeBridge()
		if errors.Is(err, syscall.EADDRINUSE) {
			return nil, app.ErrServer(
				fmt.Sprintf("Port %d is already in use. Pick another with --port or \"config set server.port\".", ctx.Port()),
				map[string]any{"port": ctx.Port()},
			)
		}
		return nil, app.ErrServer(fmt.Sprintf("Could not start the server on %s: %s", addr, err.Error()))
	}

	if ctx.Port() == 0 {
		if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
			ctx.SetPort(tcpAddr.Port)
			if !ctx.PublicURLLocked() {
				settings, _ := config.ReadSettings()
				if strings.TrimSpace(settingString(settings, "server.public_url", "")) == "" {
					_ = ctx.ApplyPublicURL("")
				}
			}
		}
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	done := make(chan error, 1)
	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			done <- err
		}
		close(done)
	}()

	return &Running{
		Ctx:     ctx,
		Server:  srv,
		closeFn: closeBridge,
		done:    done,
	}, nil
}
