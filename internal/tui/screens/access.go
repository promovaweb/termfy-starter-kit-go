// Access tab: who can reach the web mode, managed from the terminal.
//
// Three panels read from the encrypted vault (@auth/ entries):
//
//   - Users: name, creation and last login. a creates a user, p changes the
//     password of the selected user, d removes it. Removing the last user
//     warns that the server goes back to first access, with a setup code.
//   - API tokens: name, prefix, scopes, expiry and last use. a creates a
//     token (name, scopes and expiry: none, 30, 90 or 365 days), o rotates
//     the selected token, d revokes it.
//   - Connections: OAuth client, state, scopes and last use. d disconnects.
//
// a and d act on the panel in focus; p and o always act on the selected user
// and token. u, t and c focus a panel; Tab and Shift+Tab walk the panel
// switches, rows and buttons; ↑ ↓ j k move in the list in focus. Remove,
// revoke, rotate and disconnect ask for confirmation, and a confirmed action
// applies to the item the dialog showed even if the list changes while open.
//
// New passwords ask first: generate a strong one or type it twice. A
// generated password and a new or rotated token go to ctx.Secret, hidden
// until v; they never enter a panel. Every vault write and argon2id hash runs
// in ctx.Do with visible progress so the keyboard never freezes.
package screens

import (
	"fmt"
	"strings"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
)

// AccessPanel identifies one of the three panels of the Access tab.
type AccessPanel string

// Panels of the Access tab, in Tab order.
const (
	PanelUsers   AccessPanel = "users"
	PanelTokens  AccessPanel = "tokens"
	PanelClients AccessPanel = "clients"
)

var accessPanels = []AccessPanel{PanelUsers, PanelTokens, PanelClients}

var accessTitles = map[AccessPanel]string{
	PanelUsers:   "Users",
	PanelTokens:  "API tokens",
	PanelClients: "Connections",
}

var accessPanelKeys = map[AccessPanel]string{
	PanelUsers:   "u",
	PanelTokens:  "t",
	PanelClients: "c",
}

// TokenValidityOption describes one expiry option for a new API token.
// Days == 0 means no expiry.
type TokenValidityOption struct {
	Label string
	Days  int
}

// TokenValidity lists the expiry choices for a new API token.
var TokenValidity = []TokenValidityOption{
	{Label: "No expiry", Days: 0},
	{Label: "30 days", Days: 30},
	{Label: "90 days", Days: 90},
	{Label: "365 days", Days: 365},
}

// TokenScopeOption describes one permission preset for a new API token.
type TokenScopeOption struct {
	Label  string
	Scopes []auth.Scope
}

// TokenScopes lists the permission choices for a new API token.
var TokenScopes = []TokenScopeOption{
	{Label: "read and write (tools that change data)", Scopes: []auth.Scope{auth.ScopeRead, auth.ScopeWrite}},
	{Label: "read only", Scopes: []auth.Scope{auth.ScopeRead}},
	{Label: "admin (also manages tokens and settings)", Scopes: []auth.Scope{auth.ScopeRead, auth.ScopeWrite, auth.ScopeAdmin}},
}

// PasswordChoices are the two options of the password choice dialog.
var PasswordChoices = []string{"Generate a strong password", "Type a password"}

type accessLoaded struct {
	users   []auth.UserInfo
	tokens  []auth.ApiTokenInfo
	clients []auth.OAuthClientInfo
	err     error
}

type accessUserCreated struct {
	username  string
	password  string
	generated bool
	err       error
}

type accessPasswordChanged struct {
	username  string
	password  string
	generated bool
	err       error
}

type accessUserRemoved struct {
	username       string
	removed        bool
	last           bool
	confirmLastNow bool
	err            error
}

type accessTokenCreated struct {
	created auth.CreatedApiToken
	err     error
}

type accessTokenRotated struct {
	rotated auth.RotatedApiToken
	err     error
}

type accessTokenRevoked struct {
	label   string
	revoked bool
	err     error
}

type accessClientDisconnected struct {
	label   string
	revoked bool
	err     error
}

// Access is the Access tab.
type Access struct {
	tui.BaseScreen
	loaded  bool
	err     error
	busy    string
	focused AccessPanel

	users   []auth.UserInfo
	tokens  []auth.ApiTokenInfo
	clients []auth.OAuthClientInfo

	selected map[AccessPanel]string
	tables   map[AccessPanel]*tui.Table

	lastFocus string
}

// NewAccess returns an independent Access tab.
func NewAccess() *Access {
	s := &Access{
		focused:  PanelUsers,
		selected: map[AccessPanel]string{},
		tables: map[AccessPanel]*tui.Table{
			PanelUsers: {
				Columns: []tui.Column{
					{Key: "user", Title: "User"},
					{Key: "created", Title: "Created"},
					{Key: "login", Title: "Last login"},
				},
			},
			PanelTokens: {
				Columns: []tui.Column{
					{Key: "name", Title: "Name"},
					{Key: "prefix", Title: "Prefix"},
					{Key: "scopes", Title: "Scopes"},
					{Key: "expires", Title: "Expires"},
					{Key: "used", Title: "Last used"},
				},
			},
			PanelClients: {
				Columns: []tui.Column{
					{Key: "client", Title: "Client"},
					{Key: "state", Title: "State"},
					{Key: "scopes", Title: "Scopes"},
					{Key: "used", Title: "Last used"},
				},
			},
		},
	}
	return s
}

// ID returns "access".
func (s *Access) ID() string { return "access" }

// Title returns the tab title.
func (s *Access) Title() string { return "Access" }

// Icon returns the tab icon.
func (s *Access) Icon() tui.IconName { return tui.IconUser }

// Description returns the line shown in help and palette.
func (s *Access) Description() string {
	return "Web mode access: users, API tokens and OAuth connections"
}

// Watch returns credentials.json and master.key.
func (s *Access) Watch() []string {
	return []string{config.CredentialsPath(), config.MasterKeyPath()}
}

// Actions returns the keyboard actions of the Access tab.
func (s *Access) Actions() []tui.Action {
	return []tui.Action{
		{Keys: []string{"a"}, Description: "new", Icon: tui.IconVault, Run: s.create},
		{Keys: []string{"p"}, Description: "password", Icon: tui.IconSettings, Run: s.changePassword},
		{Keys: []string{"o"}, Description: "rotate", Icon: tui.IconRefresh, Run: s.rotateToken},
		{Keys: []string{"d", "delete"}, Description: "remove", Icon: tui.IconClose, Run: s.remove},
		{Keys: []string{"r"}, Description: "reload", Icon: tui.IconRefresh, Run: func(ctx *tui.Context) { ctx.Refresh() }},
		{Keys: []string{"u"}, Description: "focus users", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.focused = PanelUsers }},
		{Keys: []string{"t"}, Description: "focus API tokens", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.focused = PanelTokens }},
		{Keys: []string{"c"}, Description: "focus connections", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.focused = PanelClients }},
		{Keys: []string{"up", "k"}, Description: "previous item", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.move(-1) }},
		{Keys: []string{"down", "j"}, Description: "next item", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.move(1) }},
	}
}

func (s *Access) move(delta int) {
	tb := s.tables[s.focused]
	if tb == nil {
		return
	}
	tb.Move(delta)
	if row := tb.Current(); row != nil {
		s.selected[s.focused] = row["_id"]
	}
}

func (s *Access) selectedUser() *auth.UserInfo {
	id := s.selected[PanelUsers]
	for i := range s.users {
		if s.users[i].Username == id {
			return &s.users[i]
		}
	}
	return nil
}

func (s *Access) selectedToken() *auth.ApiTokenInfo {
	id := s.selected[PanelTokens]
	for i := range s.tokens {
		if s.tokens[i].ID == id {
			return &s.tokens[i]
		}
	}
	return nil
}

func (s *Access) selectedClient() *auth.OAuthClientInfo {
	id := s.selected[PanelClients]
	for i := range s.clients {
		if s.clients[i].ClientID == id {
			return &s.clients[i]
		}
	}
	return nil
}

func shortDay(value *string, fallback string) string {
	if value == nil || *value == "" {
		return fallback
	}
	if len(*value) >= 10 {
		return (*value)[:10]
	}
	return *value
}

func shortDayStr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	if len(value) >= 10 {
		return value[:10]
	}
	return value
}

func joinScopes(scopes []auth.Scope) string {
	if len(scopes) == 0 {
		return "-"
	}
	parts := make([]string, len(scopes))
	for i, sc := range scopes {
		parts[i] = string(sc)
	}
	return strings.Join(parts, ",")
}

func actionFailure(err error, action string) string {
	return action + " failed: " + errText(err, "unknown error")
}

// Mount reads users, tokens and OAuth clients from the vault in a command.
func (s *Access) Mount(ctx *tui.Context) {
	s.loaded = false
	s.err = nil
	ctx.Async(func() any {
		users, err := auth.ListUsers()
		if err != nil {
			return accessLoaded{err: err}
		}
		tokens, err := auth.ListApiTokens()
		if err != nil {
			return accessLoaded{err: err}
		}
		clients, err := auth.ListOAuthClients()
		if err != nil {
			return accessLoaded{err: err}
		}
		return accessLoaded{users: users, tokens: tokens, clients: clients}
	})
}

func (s *Access) syncTables(ctx *tui.Context) {
	// Users
	userRows := make([]map[string]string, 0, len(s.users))
	for _, u := range s.users {
		userRows = append(userRows, map[string]string{
			"_id":     u.Username,
			"user":    u.Username,
			"created": shortDayStr(u.CreatedAt, "never"),
			"login":   shortDay(u.LastLoginAt, "never"),
		})
	}
	s.setTableRows(PanelUsers, userRows)

	// Tokens
	tokenRows := make([]map[string]string, 0, len(s.tokens))
	for _, tk := range s.tokens {
		tokenRows = append(tokenRows, map[string]string{
			"_id":     tk.ID,
			"name":    tk.Name,
			"prefix":  tk.Prefix + "…",
			"scopes":  joinScopes(tk.Scopes),
			"expires": shortDay(tk.ExpiresAt, "no expiry"),
			"used":    shortDay(tk.LastUsedAt, "never"),
		})
	}
	s.setTableRows(PanelTokens, tokenRows)

	// Connections
	clientRows := make([]map[string]string, 0, len(s.clients))
	connected := 0
	for _, c := range s.clients {
		state := "not connected"
		if c.Connected {
			state = "connected"
			connected++
		}
		clientRows = append(clientRows, map[string]string{
			"_id":    c.ClientID,
			"client": c.Name,
			"state":  state,
			"scopes": joinScopes(c.Scopes),
			"used":   shortDay(c.LastUsedAt, "never"),
		})
	}
	s.setTableRows(PanelClients, clientRows)

	ctx.Status(fmt.Sprintf("%s · %s · %d/%d connected",
		plural(len(s.users), "user"),
		plural(len(s.tokens), "token"),
		connected, len(s.clients),
	))
}

func (s *Access) setTableRows(id AccessPanel, rows []map[string]string) {
	tb := s.tables[id]
	tb.SetRows(rows)
	want := s.selected[id]
	found := false
	for i, r := range tb.Rows() {
		if r["_id"] == want {
			tb.Select(i)
			found = true
			break
		}
	}
	if !found {
		tb.Select(0)
	}
	if row := tb.Current(); row != nil {
		s.selected[id] = row["_id"]
	} else {
		s.selected[id] = ""
	}
}

// Update handles vault reads and async mutation results.
func (s *Access) Update(ctx *tui.Context, msg any) {
	switch msg := msg.(type) {
	case accessLoaded:
		s.loaded = true
		s.err = msg.err
		if msg.err != nil {
			s.users, s.tokens, s.clients = nil, nil, nil
			ctx.Status("Vault unavailable")
			ctx.Notify(errText(msg.err, "Could not open the vault"), tui.ToneError)
			return
		}
		s.users = msg.users
		s.tokens = msg.tokens
		s.clients = msg.clients
		s.syncTables(ctx)

	case accessUserCreated:
		s.busy = ""
		if msg.err != nil {
			ctx.Notify(actionFailure(msg.err, "Creating the user"), tui.ToneError)
			return
		}
		s.selected[PanelUsers] = msg.username
		ctx.Refresh()
		ctx.Notify(fmt.Sprintf("User %q created", msg.username), tui.ToneOK)
		if msg.generated {
			s.revealPassword(ctx, msg.username, msg.password)
		}

	case accessPasswordChanged:
		s.busy = ""
		if msg.err != nil {
			ctx.Notify(actionFailure(msg.err, "Changing the password"), tui.ToneError)
			return
		}
		ctx.Refresh()
		ctx.Notify(fmt.Sprintf("Password of %q changed", msg.username), tui.ToneOK)
		if msg.generated {
			s.revealPassword(ctx, msg.username, msg.password)
		}

	case accessUserRemoved:
		s.busy = ""
		if msg.err != nil {
			ctx.Notify(actionFailure(msg.err, "Removing the user"), tui.ToneError)
			return
		}
		if msg.confirmLastNow {
			s.confirmRemoveUser(ctx, msg.username, true)
			return
		}
		if !msg.removed {
			ctx.Notify(fmt.Sprintf("User %q no longer exists", msg.username), tui.ToneWarn)
			ctx.Refresh()
			return
		}
		ctx.Refresh()
		if msg.last {
			ctx.Notify(fmt.Sprintf("User %q removed. The server is back to first access.", msg.username), tui.ToneOK)
		} else {
			ctx.Notify(fmt.Sprintf("User %q removed", msg.username), tui.ToneOK)
		}

	case accessTokenCreated:
		s.busy = ""
		if msg.err != nil {
			ctx.Notify(actionFailure(msg.err, "Creating the token"), tui.ToneError)
			return
		}
		s.selected[PanelTokens] = msg.created.Info.ID
		ctx.Refresh()
		ctx.Secret(tui.SecretOptions{
			Title:   "Token " + msg.created.Info.Name,
			Message: fmt.Sprintf("API token %q for Authorization: Bearer.", msg.created.Info.Name),
			Value:   msg.created.Token,
		}, nil)

	case accessTokenRotated:
		s.busy = ""
		if msg.err != nil {
			ctx.Notify(actionFailure(msg.err, "Rotating the token"), tui.ToneError)
			return
		}
		s.selected[PanelTokens] = msg.rotated.Info.ID
		ctx.Refresh()
		ctx.Secret(tui.SecretOptions{
			Title:   "Token " + msg.rotated.Info.Name,
			Message: fmt.Sprintf("New value of API token %q. The old value no longer works.", msg.rotated.Info.Name),
			Value:   msg.rotated.Token,
		}, nil)

	case accessTokenRevoked:
		s.busy = ""
		if msg.err != nil {
			ctx.Notify(actionFailure(msg.err, "Revoking the token"), tui.ToneError)
			return
		}
		if !msg.revoked {
			ctx.Notify(fmt.Sprintf("Token %q no longer exists", msg.label), tui.ToneWarn)
			ctx.Refresh()
			return
		}
		ctx.Refresh()
		ctx.Notify(fmt.Sprintf("Token %q revoked", msg.label), tui.ToneOK)

	case accessClientDisconnected:
		s.busy = ""
		if msg.err != nil {
			ctx.Notify(actionFailure(msg.err, "Disconnecting"), tui.ToneError)
			return
		}
		if !msg.revoked {
			ctx.Notify(fmt.Sprintf("%s is no longer registered", msg.label), tui.ToneWarn)
			ctx.Refresh()
			return
		}
		ctx.Refresh()
		ctx.Notify(fmt.Sprintf("%s disconnected", msg.label), tui.ToneOK)
	}
}

func (s *Access) guardReady(ctx *tui.Context) bool {
	if !s.loaded || s.err != nil {
		return false
	}
	if s.busy != "" {
		ctx.Notify(s.busy, tui.ToneInfo)
		return false
	}
	return true
}

func (s *Access) revealPassword(ctx *tui.Context, username, password string) {
	ctx.Secret(tui.SecretOptions{
		Title:   "Password for " + username,
		Message: fmt.Sprintf("Generated password of %q for the web app login.", username),
		Value:   password,
	}, nil)
}

func (s *Access) askPassword(ctx *tui.Context, username string, done func(password string, generated bool)) {
	ctx.Choose(tui.ChooseOptions{
		Title: "Password for " + username,
		Items: PasswordChoices,
	}, func(how int, ok bool) {
		if !ok {
			return
		}
		if how == 0 {
			pw, err := auth.GeneratePassword()
			if err != nil {
				ctx.Notify(actionFailure(err, "Generating a password"), tui.ToneError)
				return
			}
			done(pw, true)
			return
		}
		ctx.Prompt(tui.PromptOptions{
			Title:  "Password for " + username,
			Label:  fmt.Sprintf("Password (at least %d characters)", auth.PasswordMin),
			Secret: true,
			Validate: func(v string) string {
				if len(v) < auth.PasswordMin {
					return fmt.Sprintf("Use at least %d characters.", auth.PasswordMin)
				}
				if len(v) > 256 {
					return "Use at most 256 characters."
				}
				return ""
			},
		}, func(first string, ok bool) {
			if !ok {
				return
			}
			ctx.Prompt(tui.PromptOptions{
				Title:  "Password for " + username,
				Label:  "Type the password again",
				Secret: true,
				Validate: func(v string) string {
					if v != first {
						return "The passwords do not match."
					}
					return ""
				},
			}, func(second string, ok bool) {
				if !ok {
					return
				}
				if second != first {
					ctx.Notify("The passwords do not match. Nothing changed.", tui.ToneError)
					return
				}
				done(first, false)
			})
		})
	})
}

func (s *Access) newUser(ctx *tui.Context) {
	if !s.guardReady(ctx) {
		return
	}
	s.focused = PanelUsers
	existing := map[string]bool{}
	for _, u := range s.users {
		existing[u.Username] = true
	}
	ctx.Prompt(tui.PromptOptions{
		Title:       "New user",
		Label:       "Username",
		Placeholder: "alice",
		Validate: func(v string) string {
			name := strings.ToLower(strings.TrimSpace(v))
			if !auth.IsValidUsername(name) {
				return "Use 2 to 32 lower-case letters, digits, dot, hyphen or underscore."
			}
			if existing[name] {
				return fmt.Sprintf("User %q already exists. Press p to change the password.", name)
			}
			return ""
		},
	}, func(input string, ok bool) {
		if !ok {
			return
		}
		username := strings.ToLower(strings.TrimSpace(input))
		s.askPassword(ctx, username, func(password string, generated bool) {
			s.busy = fmt.Sprintf("Creating user %q…", username)
			ctx.Do(func() any {
				_, err := auth.CreateUser(username, password)
				return accessUserCreated{username: username, password: password, generated: generated, err: err}
			})
		})
	})
}

func (s *Access) changePassword(ctx *tui.Context) {
	if !s.guardReady(ctx) {
		return
	}
	s.focused = PanelUsers
	user := s.selectedUser()
	if user == nil {
		ctx.Notify("No user selected. Press a to create one.", tui.ToneInfo)
		return
	}
	username := user.Username
	s.askPassword(ctx, username, func(password string, generated bool) {
		s.busy = fmt.Sprintf("Updating password for %q…", username)
		ctx.Do(func() any {
			err := auth.SetPassword(username, password)
			return accessPasswordChanged{username: username, password: password, generated: generated, err: err}
		})
	})
}

func (s *Access) confirmRemoveUser(ctx *tui.Context, username string, last bool) {
	bin := app.GetManifest().Bin
	title := "Remove user"
	msg := fmt.Sprintf("%q can no longer log in to the web app.", username)
	if last {
		title = "Remove the last user"
		msg = fmt.Sprintf("%q is the last user. The server goes back to first access: \"%s serve\" prints a setup code and the web app asks for a new user.", username, bin)
	}
	ctx.Confirm(tui.ConfirmOptions{
		Title:        title,
		Message:      msg,
		ConfirmLabel: "Remove",
		Danger:       true,
	}, func(ok bool) {
		if !ok {
			return
		}
		s.busy = fmt.Sprintf("Removing user %q…", username)
		ctx.Do(func() any {
			if !last {
				current, err := auth.ListUsers()
				if err != nil {
					return accessUserRemoved{username: username, err: err}
				}
				if len(current) == 1 && current[0].Username == username {
					return accessUserRemoved{username: username, confirmLastNow: true}
				}
			}
			removed, err := auth.RemoveUser(username)
			if err != nil {
				return accessUserRemoved{username: username, err: err}
			}
			if !removed {
				return accessUserRemoved{username: username, removed: false}
			}
			remaining, err := auth.ListUsers()
			if err != nil {
				return accessUserRemoved{username: username, removed: true, err: err}
			}
			return accessUserRemoved{username: username, removed: true, last: len(remaining) == 0}
		})
	})
}

func (s *Access) removeSelectedUser(ctx *tui.Context) {
	if !s.guardReady(ctx) {
		return
	}
	user := s.selectedUser()
	if user == nil {
		ctx.Notify("No user selected", tui.ToneInfo)
		return
	}
	s.confirmRemoveUser(ctx, user.Username, len(s.users) == 1)
}

func (s *Access) newToken(ctx *tui.Context) {
	if !s.guardReady(ctx) {
		return
	}
	s.focused = PanelTokens
	ctx.Prompt(tui.PromptOptions{
		Title:       "New API token",
		Label:       "Name",
		Placeholder: "n8n, ci, laptop",
		Validate: func(v string) string {
			t := strings.TrimSpace(v)
			if t == "" {
				return "Type a name."
			}
			if len(t) > 80 {
				return "Use at most 80 characters."
			}
			return ""
		},
	}, func(rawName string, ok bool) {
		if !ok {
			return
		}
		name := strings.TrimSpace(rawName)
		scopeLabels := make([]string, len(TokenScopes))
		for i, o := range TokenScopes {
			scopeLabels[i] = o.Label
		}
		ctx.Choose(tui.ChooseOptions{Title: "Permissions", Items: scopeLabels}, func(scopeIdx int, ok bool) {
			if !ok {
				return
			}
			valLabels := make([]string, len(TokenValidity))
			for i, o := range TokenValidity {
				valLabels[i] = o.Label
			}
			ctx.Choose(tui.ChooseOptions{Title: "Validity", Items: valLabels}, func(valIdx int, ok bool) {
				if !ok {
					return
				}
				scopes := TokenScopes[scopeIdx].Scopes
				days := TokenValidity[valIdx].Days
				expiresAt := ""
				if days > 0 {
					expiresAt = auth.FormatISO(time.Now().Add(time.Duration(days) * 24 * time.Hour))
				}
				s.busy = fmt.Sprintf("Creating token %q…", name)
				ctx.Do(func() any {
					created, err := auth.CreateApiToken(name, scopes, expiresAt)
					return accessTokenCreated{created: created, err: err}
				})
			})
		})
	})
}

func (s *Access) rotateToken(ctx *tui.Context) {
	if !s.guardReady(ctx) {
		return
	}
	s.focused = PanelTokens
	token := s.selectedToken()
	if token == nil {
		ctx.Notify("No API token selected. Press a to create one.", tui.ToneInfo)
		return
	}
	id, label := token.ID, token.Name
	ctx.Confirm(tui.ConfirmOptions{
		Title:        "Rotate token",
		Message:      fmt.Sprintf("A new value replaces %q. Clients using the current value stop working at once; name and scopes stay.", label),
		ConfirmLabel: "Rotate",
		Danger:       true,
	}, func(ok bool) {
		if !ok {
			return
		}
		s.busy = fmt.Sprintf("Rotating token %q…", label)
		ctx.Do(func() any {
			rotated, err := auth.RotateApiToken(id, "", false)
			return accessTokenRotated{rotated: rotated, err: err}
		})
	})
}

func (s *Access) revokeSelectedToken(ctx *tui.Context) {
	if !s.guardReady(ctx) {
		return
	}
	token := s.selectedToken()
	if token == nil {
		ctx.Notify("No API token selected", tui.ToneInfo)
		return
	}
	id, label := token.ID, token.Name
	ctx.Confirm(tui.ConfirmOptions{
		Title:        "Revoke token",
		Message:      fmt.Sprintf("Clients using %q stop working at once.", label),
		ConfirmLabel: "Revoke",
		Danger:       true,
	}, func(ok bool) {
		if !ok {
			return
		}
		s.busy = fmt.Sprintf("Revoking token %q…", label)
		ctx.Do(func() any {
			revoked, err := auth.RevokeApiToken(id)
			return accessTokenRevoked{label: label, revoked: revoked, err: err}
		})
	})
}

func (s *Access) disconnectSelected(ctx *tui.Context) {
	if !s.guardReady(ctx) {
		return
	}
	client := s.selectedClient()
	if client == nil {
		ctx.Notify("No connection selected", tui.ToneInfo)
		return
	}
	clientID, label := client.ClientID, client.Name
	ctx.Confirm(tui.ConfirmOptions{
		Title:        "Disconnect",
		Message:      fmt.Sprintf("%s loses access to /mcp and must connect again.", label),
		ConfirmLabel: "Disconnect",
		Danger:       true,
	}, func(ok bool) {
		if !ok {
			return
		}
		s.busy = fmt.Sprintf("Disconnecting %s…", label)
		ctx.Do(func() any {
			revoked, err := auth.RevokeOAuthClient(clientID)
			return accessClientDisconnected{label: label, revoked: revoked, err: err}
		})
	})
}

func (s *Access) create(ctx *tui.Context) {
	switch s.focused {
	case PanelTokens:
		s.newToken(ctx)
	case PanelClients:
		ctx.Notify("ChatGPT and claude.ai connect by themselves: add the MCP URL from the Server tab as a connector.", tui.ToneInfo)
	default:
		s.newUser(ctx)
	}
}

func (s *Access) remove(ctx *tui.Context) {
	switch s.focused {
	case PanelTokens:
		s.revokeSelectedToken(ctx)
	case PanelClients:
		s.disconnectSelected(ctx)
	default:
		s.removeSelectedUser(ctx)
	}
}

func (s *Access) syncFocusFromTab(ctx *tui.Context, strips bool) {
	if !strips {
		return
	}
	var current string
	var panel AccessPanel
	for _, p := range accessPanels {
		ids := []string{
			"access." + string(p) + ".table",
			"access." + string(p) + ".new",
			"access." + string(p) + ".password",
			"access." + string(p) + ".remove",
			"access." + string(p) + ".rotate",
			"access." + string(p) + ".revoke",
			"access." + string(p) + ".disconnect",
		}
		for _, id := range ids {
			if ctx.Focused(id) {
				current = id
				panel = p
				break
			}
		}
		if current != "" {
			break
		}
	}
	if current != "" && current != s.lastFocus {
		s.focused = panel
	}
	s.lastFocus = current
}

// Render draws the three access panels (two strips on tall/wide terminals,
// one panel at a time with panel switches on compact/short terminals).
func (s *Access) Render(ctx *tui.Context, c *tui.Canvas, area tui.Rect) {
	if !s.loaded {
		tui.StateView(ctx, c, area, tui.StateViewOptions{Kind: tui.StateLoading, Title: "Opening the vault"})
		return
	}
	if s.err != nil {
		tui.StateView(ctx, c, area, tui.StateViewOptions{
			Kind:    tui.StateError,
			Title:   "Unable to open the vault",
			Message: "Check credentials.json and the master key.",
			Action:  &tui.ButtonSpec{Key: "r", Label: "reload", ID: "access.reload", OnPress: func() { ctx.Refresh() }},
		})
		return
	}

	th, sp := ctx.Theme(), ctx.Space()
	strips := ctx.Layout() != tui.LayoutCompact && ctx.Height() >= 30
	s.syncFocusFromTab(ctx, strips)

	content := area
	if s.busy != "" && content.H > 3 {
		c.Line(content.X, content.Y+content.H-1, content.W, tui.Line{
			{Text: tui.Spinner(ctx) + " ", Style: tui.Fg(th.Accent)},
			{Text: s.busy, Style: tui.Fg(th.Text)},
		})
		content.H--
	}

	counts := map[AccessPanel]int{
		PanelUsers:   len(s.users),
		PanelTokens:  len(s.tokens),
		PanelClients: len(s.clients),
	}

	if !strips {
		// Row of panel switches: focusing a switch does not change the panel;
		// Enter or a click switches to it.
		x := content.X
		y := content.Y
		for i, id := range accessPanels {
			if i > 0 {
				x += tui.ControlGap
			}
			id := id
			chipID := "access.chip." + string(id)
			label := " " + accessTitles[id] + " " + itoa(counts[id])
			st := tui.Fg(th.Text)
			if id == s.focused {
				st = tui.Style{FG: th.Accent, BG: tui.DefaultColor, Bold: true}
			} else if ctx.Hovered(chipID) {
				st = tui.Fg(th.Accent)
			}
			if ctx.Focused(chipID) {
				st.Bold, st.Underline = true, true
				st.FG = th.Accent
			}
			w := c.Line(x, y, content.X+content.W-x, tui.Line{
				tui.ShortcutBadge(th, accessPanelKeys[id]),
				{Text: label, Style: st},
			})
			r := tui.Rect{X: x, Y: y, W: w, H: 1}
			activate := func() { s.focused = id }
			c.Zone(tui.Zone{Rect: r, ID: chipID, Click: activate})
			c.Focusable(tui.FocusStop{ID: chipID, Rect: r, Activate: activate})
			x += w
		}
		cardR := tui.Rect{X: content.X, Y: content.Y + 1 + sp.GapY, W: content.W, H: content.H - 1 - sp.GapY}
		if cardR.H < 3 {
			cardR = tui.Rect{X: content.X, Y: content.Y + 1, W: content.W, H: content.H - 1}
		}
		s.renderPanel(ctx, c, cardR, s.focused)
		return
	}

	topH := (content.H - sp.GapY) / 2
	botH := content.H - sp.GapY - topH
	leftW := (content.W - sp.GapX) / 2
	rightW := content.W - sp.GapX - leftW

	usersR := tui.Rect{X: content.X, Y: content.Y, W: leftW, H: topH}
	clientsR := tui.Rect{X: content.X + leftW + sp.GapX, Y: content.Y, W: rightW, H: topH}
	tokensR := tui.Rect{X: content.X, Y: content.Y + topH + sp.GapY, W: content.W, H: botH}

	s.renderPanel(ctx, c, usersR, PanelUsers)
	s.renderPanel(ctx, c, clientsR, PanelClients)
	s.renderPanel(ctx, c, tokensR, PanelTokens)
}

func (s *Access) renderPanel(ctx *tui.Context, c *tui.Canvas, r tui.Rect, id AccessPanel) {
	if r.W < 6 || r.H < 3 {
		return
	}
	bin := app.GetManifest().Bin
	tb := s.tables[id]
	count := len(tb.Rows())
	title := accessTitles[id] + "  " + itoa(count)
	inner := tui.Panel(ctx, c, r, tui.PanelOptions{Title: title, Active: s.focused == id})
	if inner.H < 1 {
		return
	}

	var empty string
	var buttons []tui.ButtonSpec
	var activate func()

	switch id {
	case PanelUsers:
		empty = fmt.Sprintf("No users yet. Press a to create one; until then %q prints a setup code.", bin+" serve")
		activate = func() { s.changePassword(ctx) }
		buttons = []tui.ButtonSpec{
			{Key: "a", Label: "new", ID: "access.users.new", OnPress: func() { s.focused = PanelUsers; s.newUser(ctx) }},
			{Key: "p", Label: "password", ID: "access.users.password", OnPress: func() { s.focused = PanelUsers; s.changePassword(ctx) }},
			{Key: "d", Label: "remove", ID: "access.users.remove", OnPress: func() { s.focused = PanelUsers; s.removeSelectedUser(ctx) }},
		}
	case PanelTokens:
		empty = "No API tokens. Press a to create one for n8n, scripts or CI."
		buttons = []tui.ButtonSpec{
			{Key: "a", Label: "new", ID: "access.tokens.new", OnPress: func() { s.focused = PanelTokens; s.newToken(ctx) }},
			{Key: "o", Label: "rotate", ID: "access.tokens.rotate", OnPress: func() { s.focused = PanelTokens; s.rotateToken(ctx) }},
			{Key: "d", Label: "revoke", ID: "access.tokens.revoke", OnPress: func() { s.focused = PanelTokens; s.revokeSelectedToken(ctx) }},
		}
	case PanelClients:
		empty = "No connections. Add the MCP URL from the Server tab as a connector in ChatGPT or claude.ai."
		buttons = []tui.ButtonSpec{
			{Key: "d", Label: "disconnect", ID: "access.clients.disconnect", OnPress: func() { s.focused = PanelClients; s.disconnectSelected(ctx) }},
		}
	}

	bodyH := inner.H - 1
	if bodyH > 0 {
		bodyR := tui.Rect{X: inner.X, Y: inner.Y, W: inner.W, H: bodyH}
		if count > 0 {
			tb.Render(ctx, c, bodyR, tui.TableOptions{
				FocusID:    "access." + string(id) + ".table",
				OnActivate: activate,
				OnSelect: func() {
					s.focused = id
					if row := tb.Current(); row != nil {
						s.selected[id] = row["_id"]
					}
				},
			})
		} else {
			y := bodyR.Y
			for _, line := range tui.Wrap(empty, bodyR.W) {
				if y >= bodyR.Y+bodyR.H {
					break
				}
				c.Text(bodyR.X, y, bodyR.W, line, tui.Fg(ctx.Theme().TextDim))
				y++
			}
		}
	}
	tui.Buttons(ctx, c, inner.X, inner.Y+inner.H-1, inner.W, buttons)
}
