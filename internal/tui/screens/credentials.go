// Credentials tab: names of the encrypted vault and its metadata, never a
// secret value.
//
// Wide and medium show the names beside the Vault card; compact hides the
// card. a adds a credential, Enter or e replaces its value, d or Delete
// removes it after a confirmation, r reloads, ↑ k and ↓ j change the
// selection. The value is asked in a secret Prompt (bullets in the frame)
// and goes straight to config.SetCredential in a command; the screen never
// keeps it. Watches credentials.json and master.key.
package screens

import (
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
)

type credentialsLoaded struct {
	names []string
	vault config.VaultStatusInfo
	err   error
}

type credentialsChanged struct {
	message string
	err     error
}

// Credentials is the Credentials tab.
type Credentials struct {
	tui.BaseScreen
	loaded  bool
	err     error
	vault   config.VaultStatusInfo
	table   tui.Table
	current string
}

// NewCredentials returns the Credentials tab.
func NewCredentials() *Credentials {
	s := &Credentials{}
	s.table.Columns = []tui.Column{{Key: "name", Title: "Name"}}
	return s
}

// ID returns "credentials".
func (s *Credentials) ID() string { return "credentials" }

// Title returns the tab title.
func (s *Credentials) Title() string { return "Credentials" }

// Icon returns the tab icon.
func (s *Credentials) Icon() tui.IconName { return tui.IconVault }

// Description returns the line shown in help and palette.
func (s *Credentials) Description() string { return "Manage encrypted credential names" }

// Watch returns the vault and the master key file.
func (s *Credentials) Watch() []string {
	return []string{config.CredentialsPath(), config.MasterKeyPath()}
}

// Actions returns add, replace, remove, reload and the hidden selection keys.
func (s *Credentials) Actions() []tui.Action {
	return []tui.Action{
		{Keys: []string{"a"}, Description: "add", Icon: tui.IconVault, Run: func(ctx *tui.Context) { s.save(ctx, true) }},
		{Keys: []string{"enter", "e"}, Label: "Enter/e", Description: "replace value", Icon: tui.IconSettings, Run: func(ctx *tui.Context) { s.save(ctx, false) }},
		{Keys: []string{"d", "delete"}, Description: "remove", Icon: tui.IconError, Run: s.remove},
		{Keys: []string{"r"}, Description: "reload", Icon: tui.IconRefresh, Run: func(ctx *tui.Context) { ctx.Refresh() }},
		{Keys: []string{"up", "k"}, Description: "previous credential", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.move(-1) }},
		{Keys: []string{"down", "j"}, Description: "next credential", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.move(1) }},
	}
}

func (s *Credentials) move(delta int) {
	s.table.Move(delta)
	if row := s.table.Current(); row != nil {
		s.current = row["name"]
	}
}

// Mount lists the names and the vault status in a command.
func (s *Credentials) Mount(ctx *tui.Context) {
	s.loaded, s.err = false, nil
	ctx.Async(func() any {
		names, err := config.ListCredentials()
		return credentialsLoaded{names: names, vault: config.VaultStatus(), err: err}
	})
}

// Update receives the listing and the result of a change.
func (s *Credentials) Update(ctx *tui.Context, msg any) {
	switch msg := msg.(type) {
	case credentialsLoaded:
		s.loaded, s.err, s.vault = true, msg.err, msg.vault
		if msg.err != nil {
			ctx.Status("Vault unavailable")
			ctx.Notify(errText(msg.err, "Could not open vault"), tui.ToneError)
			return
		}
		rows := make([]map[string]string, 0, len(msg.names))
		for _, n := range msg.names {
			rows = append(rows, map[string]string{"name": n})
		}
		s.table.SetRows(rows)
		found := false
		for i, r := range s.table.Rows() {
			if r["name"] == s.current {
				s.table.Select(i)
				found = true
			}
		}
		if !found {
			s.table.Select(0)
		}
		s.current = ""
		if row := s.table.Current(); row != nil {
			s.current = row["name"]
		}
		ctx.Status(plural(len(rows), "credential") + " · master key: " + string(msg.vault.MasterKeySource))
	case credentialsChanged:
		if msg.err != nil {
			ctx.Notify(errText(msg.err, "Could not change the vault. Check the vault and master key."), tui.ToneError)
			return
		}
		ctx.Refresh()
		ctx.Notify(msg.message, tui.ToneOK)
	}
}

// save asks for a name (when adding) and the secret value, then stores it.
func (s *Credentials) save(ctx *tui.Context, adding bool) {
	if !s.loaded || s.err != nil {
		return
	}
	askValue := func(name string) {
		ctx.Prompt(tui.PromptOptions{
			Title: "Set " + name, Label: "Secret value", Secret: true,
			Validate: func(v string) string {
				if v == "" {
					return "The credential value cannot be empty"
				}
				return ""
			},
		}, func(value string, ok bool) {
			if !ok {
				return
			}
			ctx.Async(func() any {
				return credentialsChanged{message: "Credential saved", err: config.SetCredential(name, value)}
			})
		})
	}
	if !adding {
		if s.current != "" {
			askValue(s.current)
		}
		return
	}
	ctx.Prompt(tui.PromptOptions{
		Title: "Add credential", Label: "Name", Placeholder: "service.api_key",
		Validate: func(v string) string {
			if _, err := config.ValidateName(v); err != nil {
				return errText(err, "Invalid name")
			}
			return ""
		},
	}, func(input string, ok bool) {
		if !ok {
			return
		}
		name, err := config.ValidateName(input)
		if err != nil {
			ctx.Notify(errText(err, "Invalid name"), tui.ToneError)
			return
		}
		s.current = name
		askValue(name)
	})
}

func (s *Credentials) remove(ctx *tui.Context) {
	name := s.current
	if !s.loaded || s.err != nil || name == "" {
		return
	}
	ctx.Confirm(tui.ConfirmOptions{Title: "Remove credential", Message: "Remove " + name + "?", ConfirmLabel: "Remove", Danger: true}, func(ok bool) {
		if !ok {
			return
		}
		ctx.Async(func() any {
			_, err := config.RemoveCredential(name)
			return credentialsChanged{message: "Credential removed", err: err}
		})
	})
}

// Render draws the names and the vault card.
func (s *Credentials) Render(ctx *tui.Context, c *tui.Canvas, area tui.Rect) {
	if !s.loaded {
		tui.StateView(ctx, c, area, tui.StateViewOptions{Kind: tui.StateLoading, Title: "Opening the vault"})
		return
	}
	if s.err != nil {
		tui.StateView(ctx, c, area, tui.StateViewOptions{
			Kind: tui.StateError, Title: "Unable to open vault",
			Message: "Check credentials.json and the master key, then press r.",
			Action:  &tui.ButtonSpec{Key: "r", Label: "reload", ID: "credentials.reload", OnPress: func() { ctx.Refresh() }},
		})
		return
	}
	sp := ctx.Space()
	compact := ctx.Layout() == tui.LayoutCompact
	rows := len(s.table.Rows())
	h := min(area.H, max(8+2*sp.CardPadY, rows+4+2*sp.CardPadY))
	listR := tui.Rect{X: area.X, Y: area.Y, W: area.W, H: h}
	var vaultR tui.Rect
	if !compact {
		vaultW := area.W * 45 / 100
		listR.W = area.W - vaultW - sp.GapX
		vaultR = tui.Rect{X: listR.X + listR.W + sp.GapX, Y: area.Y, W: vaultW, H: h}
	}
	inner := tui.Panel(ctx, c, listR, tui.PanelOptions{Title: "Credentials", Active: true})
	if rows == 0 {
		tui.StateView(ctx, c, inner, tui.StateViewOptions{
			Kind: tui.StateEmpty, Title: "No credentials", Message: "Add a secret to the encrypted vault.",
			Action: &tui.ButtonSpec{Key: "a", Label: "add", ID: "credentials.add", OnPress: func() { s.save(ctx, true) }},
		})
	} else {
		s.table.Render(ctx, c, inner, tui.TableOptions{
			FocusID:    "credentials.table",
			OnActivate: func() { s.save(ctx, false) },
			OnSelect: func() {
				if row := s.table.Current(); row != nil {
					s.current = row["name"]
				}
			},
		})
	}
	if compact || vaultR.W < 10 {
		return
	}
	th := ctx.Theme()
	vin := tui.Panel(ctx, c, vaultR, tui.PanelOptions{Title: "Vault"})
	lines := tui.KeyValueTable(ctx, []tui.KVRow{
		tui.KV("Master key", string(s.vault.MasterKeySource)),
		tui.KV("Count", itoa(s.vault.Count)),
	})
	lines = append(lines, tui.Dim(ctx, "File"), tui.L(tui.FitText(s.vault.File, vin.W, true), tui.Fg(th.TextDim)))
	for i, l := range lines {
		if i >= vin.H {
			break
		}
		c.Line(vin.X, vin.Y+i, vin.W, l)
	}
}
