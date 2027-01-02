package sdkbridge

import (
	"context"
	"errors"
	"testing"

	"github.com/promovaweb/go-sdk/identity"
	"github.com/promovaweb/go-sdk/mcp/accounts"
	"github.com/promovaweb/go-sdk/tenant"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

func TestPrincipalToActor(t *testing.T) {
	anon := PrincipalToActor(nil, "")
	if anon.IsAuthenticated() || anon.Type != identity.TypeAnonymous {
		t.Fatalf("expected anonymous actor, got %+v", anon)
	}

	tok := PrincipalToActor(&auth.Principal{
		Kind:    auth.PrincipalAPIToken,
		Subject: "tok_123",
		Label:   "ci-bot",
		Scopes:  []auth.Scope{auth.ScopeRead, auth.ScopeWrite},
	}, "acme")
	if !tok.IsAuthenticated() || tok.Type != identity.TypeService {
		t.Fatalf("expected service actor, got %+v", tok)
	}
	if tok.TenantID != "acme" || !tok.HasScope(string(auth.ScopeWrite)) {
		t.Fatalf("unexpected actor fields: %+v", tok)
	}

	oauth := PrincipalToActor(&auth.Principal{
		Kind:    auth.PrincipalOAuth,
		Subject: "usr_42",
		Label:   "claude",
	}, "org-1")
	if oauth.Type != identity.TypeAgent {
		t.Fatalf("expected agent actor for oauth, got %q", oauth.Type)
	}
}

func TestContextWithPrincipalFailClosedTenant(t *testing.T) {
	p := &auth.Principal{
		Kind:    auth.PrincipalSession,
		Subject: "luiz",
		Label:   "Luiz",
		Scopes:  []auth.Scope{auth.ScopeRead},
	}

	ctx, err := ContextWithPrincipal(context.Background(), p, "tenant_ok")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	actor, ok := identity.FromContext(ctx)
	if !ok || actor.ID != "luiz" || actor.Type != identity.TypeUser {
		t.Fatalf("unexpected actor in context: %+v (ok=%v)", actor, ok)
	}
	tid, ok := tenant.FromContext(ctx)
	if !ok || tid != "tenant_ok" {
		t.Fatalf("unexpected tenant in context: %q (ok=%v)", tid, ok)
	}

	if _, err := ContextWithPrincipal(context.Background(), p, "../evil"); !errors.Is(err, tenant.ErrInvalidTenant) {
		t.Fatalf("expected ErrInvalidTenant for traversal, got %v", err)
	}
}

func TestRegisterVaultAccounts(t *testing.T) {
	type fakeCfg struct {
		APIKey string
	}
	type fakeClient struct {
		Key string
	}

	reg := accounts.NewRegistry(
		func(e accounts.Entry[fakeCfg]) (*fakeClient, error) {
			return &fakeClient{Key: e.Config.APIKey}, nil
		},
		accounts.WithServiceName("asaas"),
		accounts.WithAllowedEnvironments("sandbox", "production"),
	)

	v := config.Vault{
		"@internal.key":   "hidden",
		"asaas.sandbox":   "key_hmlg_123",
		"asaas.prod":      "key_prod_456",
		"other.unrelated": "ignored",
	}

	n, err := RegisterVaultAccounts(v, "local", reg, "asaas.", func(alias, secret string) (accounts.Entry[fakeCfg], error) {
		env := "sandbox"
		if alias == "prod" {
			env = "production"
		}
		return accounts.Entry[fakeCfg]{
			Alias:       alias,
			Label:       "Conta " + alias,
			Environment: env,
			Config:      fakeCfg{APIKey: secret},
		}, nil
	})
	if err != nil {
		t.Fatalf("RegisterVaultAccounts failed: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 registered accounts, got %d", n)
	}

	list := reg.List("local")
	if len(list) != 2 {
		t.Fatalf("expected 2 listed accounts, got %d", len(list))
	}
	if list[0].Alias != "prod" || list[1].Alias != "sandbox" {
		t.Fatalf("unexpected sorted aliases: %+v", list)
	}
}
