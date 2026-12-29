// Status of the web mode shared by `server status`, the `server_status` MCP
// tool and the TUI Server screen. Reads settings and the vault and probes
// /healthz; never returns secrets.
package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// ServerStatus summarizes the configured address, running state and auth counts.
type ServerStatus struct {
	Host           string           `json:"host"`
	Port           int              `json:"port"`
	PublicURL      string           `json:"publicUrl"`
	MCPURL         string           `json:"mcpUrl"`
	Running        bool             `json:"running"`
	RunningVersion *string          `json:"runningVersion"`
	Auth           auth.AuthSummary `json:"auth"`
}

func settingString(s config.Settings, key, fallback string) string {
	v, ok := config.GetPath(s, key)
	if !ok || v == nil {
		return fallback
	}
	if str, ok := v.(string); ok {
		return str
	}
	return fallback
}

func settingInt(s config.Settings, key string, fallback int) int {
	v, ok := config.GetPath(s, key)
	if !ok || v == nil {
		return fallback
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return fallback
	}
}

func settingBool(s config.Settings, key string, fallback bool) bool {
	v, ok := config.GetPath(s, key)
	if !ok || v == nil {
		return fallback
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return fallback
}

// Status reads the configured server address, probes /healthz and returns
// the authentication summary without secrets.
func Status(ctx context.Context, timeout time.Duration) (ServerStatus, error) {
	if timeout <= 0 {
		timeout = 800 * time.Millisecond
	}
	settings, err := config.ReadSettings()
	if err != nil {
		return ServerStatus{}, err
	}
	host := settingString(settings, "server.host", "127.0.0.1")
	port := settingInt(settings, "server.port", config.DefaultServerPort())
	local := LocalBaseURL(host, port)
	rawPublic := settingString(settings, "server.public_url", "")
	publicURL := local
	if norm, err := config.NormalizePublicURL(rawPublic); err == nil {
		if norm != "" {
			publicURL = norm
		}
	} else if trimmed := strings.TrimRight(rawPublic, "/"); trimmed != "" {
		publicURL = trimmed
	}

	running := false
	var runningVersion *string
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, local+"/healthz", nil)
	if err == nil {
		client := &http.Client{Timeout: timeout}
		if resp, err := client.Do(req); err == nil {
			defer resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				var body struct {
					Name    string `json:"name"`
					Version string `json:"version"`
				}
				if json.NewDecoder(resp.Body).Decode(&body) == nil && body.Name == app.GetManifest().Bin {
					running = true
					if body.Version != "" {
						v := body.Version
						runningVersion = &v
					}
				}
			}
		}
	}

	summary, err := auth.AuthSummaryOf()
	if err != nil {
		return ServerStatus{}, err
	}
	return ServerStatus{
		Host:           host,
		Port:           port,
		PublicURL:      publicURL,
		MCPURL:         publicURL + "/mcp",
		Running:        running,
		RunningVersion: runningVersion,
		Auth:           summary,
	}, nil
}
