/**
 * Guided API token creation (spec 0005): pure logic, no React. The uses and
 * their suggested name, access level and expiry, the conversion between an
 * access level and API scopes, expiry dates and the client configuration
 * blocks shown after creation. The token name never enters a command: the
 * commands use only the binary name and the server URL, and the URL is
 * shell-escaped even so.
 */
import type { Scope } from "./api-types";

/** Where the person will use the token. */
export type TokenUseId = "claude-code" | "codex" | "n8n" | "script-ci" | "other";

/** Access level shown in step 2; the scopes are derived from it. */
export type AccessLevel = "read-only" | "read-change" | "full";

/** Expiry choices in days; 0 means the token never expires. */
export type ExpiryDays = 0 | 30 | 90 | 365;

/** One of the five uses of step 1, with the step 2 suggestion it carries. */
export interface TokenUse {
  id: TokenUseId;
  title: string;
  detail: string;
  /** Suggested token name; empty for "other", where the person picks one. */
  suggestedName: string;
  level: AccessLevel;
  expiryDays: ExpiryDays;
}

/** The five uses, in the order the cards are shown. */
export const TOKEN_USES: TokenUse[] = [
  { id: "claude-code", title: "Claude Code", detail: "An agent in the terminal, with the MCP tools of this server.", suggestedName: "claude-code", level: "read-change", expiryDays: 90 },
  { id: "codex", title: "Codex", detail: "An agent in the terminal, with the MCP tools of this server.", suggestedName: "codex", level: "read-change", expiryDays: 90 },
  { id: "n8n", title: "n8n", detail: "A workflow that calls this server from an MCP node.", suggestedName: "n8n", level: "read-change", expiryDays: 365 },
  { id: "script-ci", title: "Script or CI", detail: "A script or pipeline that calls the HTTP API or the tools.", suggestedName: "ci", level: "read-only", expiryDays: 90 },
  { id: "other", title: "Something else", detail: "Another MCP client or a tool you connect yourself.", suggestedName: "", level: "read-only", expiryDays: 90 },
];

/** Looks up a use by id. */
export function tokenUse(id: TokenUseId): TokenUse {
  return TOKEN_USES.find((use) => use.id === id) ?? TOKEN_USES[TOKEN_USES.length - 1];
}

/** One access level of step 2 and the scopes it grants. */
export interface AccessLevelInfo {
  id: AccessLevel;
  title: string;
  detail: string;
  scopes: Scope[];
}

/** The three access levels, from the narrowest to the widest. */
export const ACCESS_LEVELS: AccessLevelInfo[] = [
  { id: "read-only", title: "Read only", detail: "List tools and call the ones that only read.", scopes: ["read"] },
  { id: "read-change", title: "Read and change", detail: "Also call tools that create, change or delete.", scopes: ["read", "write"] },
  { id: "full", title: "Full administration", detail: "Also manage tokens, settings and credentials.", scopes: ["read", "write", "admin"] },
];

/** Scopes granted by an access level. */
export function levelToScopes(level: AccessLevel): Scope[] {
  return [...(ACCESS_LEVELS.find((item) => item.id === level) ?? ACCESS_LEVELS[0]).scopes];
}

/** Access level that matches a scope list; widest wins, like the server. */
export function scopesToLevel(scopes: Scope[]): AccessLevel {
  if (scopes.includes("admin")) return "full";
  if (scopes.includes("write")) return "read-change";
  return "read-only";
}

/** The expiry choices of step 2. */
export const EXPIRY_OPTIONS: Array<{ days: ExpiryDays; label: string }> = [
  { days: 30, label: "30 days" },
  { days: 90, label: "90 days" },
  { days: 365, label: "1 year" },
  { days: 0, label: "Never" },
];

/**
 * First free name for a suggestion: the name itself, or `name-2`, `name-3`
 * and so on while a token with that name exists. Empty stays empty.
 */
export function freeName(suggested: string, existingNames: string[]): string {
  if (!suggested) return "";
  const taken = new Set(existingNames.map((name) => name.trim().toLowerCase()));
  if (!taken.has(suggested.toLowerCase())) return suggested;
  for (let n = 2; ; n++) {
    const candidate = `${suggested}-${n}`;
    if (!taken.has(candidate.toLowerCase())) return candidate;
  }
}

/** ISO date of the expiry, or null when the token never expires. */
export function expiryISO(days: ExpiryDays, now: Date = new Date()): string | null {
  if (days === 0) return null;
  return new Date(now.getTime() + days * 86_400_000).toISOString();
}

/** Expiry date in full, for the line next to the validity choice. */
export function expiryDateLabel(days: ExpiryDays, now: Date = new Date()): string {
  if (days === 0) return "";
  return new Date(now.getTime() + days * 86_400_000).toLocaleDateString(undefined, { dateStyle: "full" });
}

/** Environment variable that holds the token for the Codex command. */
export function tokenEnvVar(bin: string): string {
  const clean = bin.toUpperCase().replace(/[^A-Z0-9]+/g, "_").replace(/^_+|_+$/g, "") || "APP";
  return `${clean}_API_TOKEN`;
}

/**
 * Quotes a value for a POSIX shell when it is not plain: safe characters go
 * bare, anything else is single-quoted with embedded quotes escaped.
 */
export function shellQuote(value: string): string {
  if (/^[A-Za-z0-9@%_+=:,./-]+$/.test(value)) return value;
  return `'${value.replace(/'/g, `'\\''`)}'`;
}

/** Server origin (the public URL without a trailing slash). */
export function serverOrigin(mcpUrl: string): string {
  return mcpUrl.replace(/\/mcp\/?$/, "").replace(/\/$/, "");
}

/** True when the address only reaches this computer. */
export function isLocalAddress(url: string): boolean {
  try {
    const host = new URL(url).hostname.toLowerCase();
    return host === "localhost" || host === "127.0.0.1" || host === "::1" || host === "[::1]";
  } catch {
    return false;
  }
}

/** One labelled configuration block of step 3, with its own copy button. */
export interface ConfigBlock {
  label: string;
  value: string;
}

/** Addresses and the fresh token the configuration blocks are built with. */
export interface TokenGuideContext {
  bin: string;
  mcpUrl: string;
  token: string;
}

/** Instruction shown with the blocks, for a client configured on screen. */
export function configNote(useId: TokenUseId): string {
  if (useId !== "n8n") return "";
  return "In the MCP Client Tool node, paste the Endpoint, choose HTTP Streamable in Server Transport and Bearer Auth in Authentication, then create the credential with the API token above.";
}

/**
 * Configuration blocks for the chosen use, with the real token and MCP
 * address. Commands use only the binary name and the URL (shell-escaped);
 * the token name never enters a command, so a name with quotes, `$` or a
 * backtick cannot break or inject into them.
 */
export function configBlocks(useId: TokenUseId, ctx: TokenGuideContext): ConfigBlock[] {
  const mcpUrl = shellQuote(ctx.mcpUrl);
  const bearer = `Bearer ${ctx.token}`;
  switch (useId) {
    case "claude-code":
      return [{ label: "Claude Code command", value: `claude mcp add --transport http ${ctx.bin} ${mcpUrl} --header "Authorization: ${bearer}"` }];
    case "codex": {
      const envVar = tokenEnvVar(ctx.bin);
      return [
        { label: "Set the token", value: `export ${envVar}=${ctx.token}` },
        { label: "Codex command", value: `codex mcp add ${ctx.bin} --url ${mcpUrl} --bearer-token-env-var ${envVar}` },
      ];
    }
    case "n8n":
      return [
        { label: "Endpoint", value: ctx.mcpUrl },
      ];
    case "script-ci":
      return [{ label: "Call the API", value: `curl -H "Authorization: ${bearer}" ${shellQuote(`${serverOrigin(ctx.mcpUrl)}/api/v1/tools`)}` }];
    case "other":
      return [
        { label: "Authorization header", value: `Authorization: ${bearer}` },
        {
          label: "MCP servers JSON",
          value: JSON.stringify({ mcpServers: { [ctx.bin]: { type: "http", url: ctx.mcpUrl, headers: { Authorization: bearer } } } }, null, 2),
        },
      ];
  }
}
