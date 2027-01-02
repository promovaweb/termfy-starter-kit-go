// Package sdkbridge connects termfy-starter-kit-go internals (auth.Principal
// and encrypted config.Vault) to github.com/promovaweb/go-sdk modules
// (identity, tenant, and mcp/accounts).
package sdkbridge

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/promovaweb/go-sdk/identity"
	"github.com/promovaweb/go-sdk/mcp/accounts"
	"github.com/promovaweb/go-sdk/tenant"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// PrincipalToActor maps a Termfy auth.Principal into an immutable go-sdk
// identity.Actor. A nil principal maps to identity.Anonymous().
func PrincipalToActor(p *auth.Principal, tenantID string) identity.Actor {
	if p == nil || strings.TrimSpace(p.Subject) == "" {
		return identity.Anonymous()
	}

	actorType := identity.TypeUser
	switch p.Kind {
	case auth.PrincipalAPIToken:
		actorType = identity.TypeService
	case auth.PrincipalOAuth:
		actorType = identity.TypeAgent
	case auth.PrincipalSession:
		actorType = identity.TypeUser
	}

	scopes := make([]string, 0, len(p.Scopes))
	for _, s := range p.Scopes {
		scopes = append(scopes, string(s))
	}

	return identity.Actor{
		ID:       p.Subject,
		Type:     actorType,
		TenantID: strings.TrimSpace(tenantID),
		Name:     p.Label,
		Scopes:   scopes,
		Metadata: map[string]string{
			"auth_kind": string(p.Kind),
		},
	}
}

// ContextWithPrincipal attaches the mapped identity.Actor to ctx and, when
// tenantID is non-empty, validates and attaches it via tenant.WithTenant
// (fail-closed on invalid tenant IDs).
func ContextWithPrincipal(ctx context.Context, p *auth.Principal, tenantID string) (context.Context, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	derived := identity.WithActor(ctx, PrincipalToActor(p, tenantID))
	if tenantID != "" {
		var err error
		derived, err = tenant.WithTenant(derived, tenantID)
		if err != nil {
			return nil, err
		}
	}
	return derived, nil
}

// VaultEntryParser turns a matched vault entry (alias with prefix stripped and
// decrypted secret value) into a go-sdk accounts.Entry ready for registration.
type VaultEntryParser[Cfg any] func(alias, secret string) (accounts.Entry[Cfg], error)

// RegisterVaultAccounts loads non-reserved entries from v whose keys start with
// prefix, strips prefix to derive the account alias, parses each entry, and
// registers it into reg under subject (for example, "local" for STDIO mode).
func RegisterVaultAccounts[Cfg any, Client any](
	v config.Vault,
	subject string,
	reg *accounts.Registry[Cfg, Client],
	prefix string,
	parse VaultEntryParser[Cfg],
) (int, error) {
	if reg == nil {
		return 0, errors.New("sdkbridge: account registry must not be nil")
	}
	if parse == nil {
		return 0, errors.New("sdkbridge: vault entry parser must not be nil")
	}

	keys := make([]string, 0, len(v))
	for k := range v {
		if config.IsReserved(k) {
			continue
		}
		if prefix != "" && !strings.HasPrefix(k, prefix) {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	count := 0
	for _, k := range keys {
		alias := strings.TrimPrefix(k, prefix)
		if strings.TrimSpace(alias) == "" {
			continue
		}
		entry, err := parse(alias, v[k])
		if err != nil {
			return count, fmt.Errorf("sdkbridge: parse vault key %q: %w", k, err)
		}
		if strings.TrimSpace(entry.Alias) == "" {
			entry.Alias = alias
		}
		if err := reg.Register(subject, entry); err != nil {
			return count, fmt.Errorf("sdkbridge: register account %q: %w", entry.Alias, err)
		}
		count++
	}
	return count, nil
}

// LoadVaultAccounts reads Termfy's encrypted credentials vault on disk and
// registers every matching account into reg under subject.
func LoadVaultAccounts[Cfg any, Client any](
	subject string,
	reg *accounts.Registry[Cfg, Client],
	prefix string,
	parse VaultEntryParser[Cfg],
) (int, error) {
	v, err := config.ReadVault()
	if err != nil {
		return 0, err
	}
	return RegisterVaultAccounts(v, subject, reg, prefix, parse)
}
