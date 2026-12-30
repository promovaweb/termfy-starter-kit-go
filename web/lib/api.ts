/**
 * Client of the HTTP API `/api/v1` for the web app (spec 1.0.0-web-mode).
 * The browser session cookie authenticates every call; same-origin writes
 * carry the `Origin` header the server checks. Errors become `ApiError`
 * with the server's code, message and field issues.
 */
import type {
  AboutResponse,
  CliDocument,
  ConfigEntry,
  CredentialEntry,
  DocsResponse,
  McpCatalog,
  OAuthClientListResponse,
  OverviewResponse,
  SessionResponse,
  TokenCreateResponse,
  TokenListResponse,
  ToolCallResponse,
  ToolSummary,
} from "./api-types";
import type { Scope } from "./api-types";

export type {
  AboutResponse,
  CliDocument,
  ConfigEntry,
  CredentialEntry,
  McpCatalog,
  OAuthClientListResponse,
  OverviewResponse,
  SessionResponse,
  TokenCreateResponse,
  TokenListResponse,
  ToolCallResponse,
  ToolSummary,
  Scope,
};
export type { ApiTokenInfo, OAuthClientInfo } from "./api-types";

/** Error answered by the API. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly issues: Array<{ path: string; message: string }> = [],
  ) {
    super(message);
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let response: Response;
  try {
    response = await fetch(path, {
      method,
      credentials: "same-origin",
      headers: body === undefined ? {} : { "content-type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "offline", "The server did not answer. Check that it is still running.");
  }
  if (response.status === 204) return undefined as T;
  const data = (await response.json().catch(() => null)) as { error?: { code: string; message: string; issues?: Array<{ path: string; message: string }> } } | null;
  if (!response.ok) {
    const error = data?.error;
    if (response.status === 401 && !path.startsWith("/api/v1/session") && !path.startsWith("/api/v1/setup")) window.dispatchEvent(new Event("session-expired"));
    throw new ApiError(response.status, error?.code ?? "http", error?.message ?? `Request failed with ${response.status}.`, error?.issues);
  }
  return data as T;
}

/** Result of testing a fresh token against `/mcp` with the token alone. */
export type TestTokenResult = { ok: true; toolCount: number } | { ok: false; status: number; message: string };

/**
 * Tests a token the way a client uses it: `tools/list` over POST `/mcp`
 * with only the bearer token (`credentials: "omit"`, never the browser
 * session). The server answers JSON; an event stream is read the same way,
 * taking the JSON-RPC message from its `data:` lines.
 */
export async function testToken(token: string): Promise<TestTokenResult> {
  let response: Response;
  try {
    response = await fetch("/mcp", {
      method: "POST",
      credentials: "omit",
      headers: { "content-type": "application/json", accept: "application/json, text/event-stream", authorization: `Bearer ${token}` },
      body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/list", params: {} }),
    });
  } catch {
    return { ok: false, status: 0, message: "The server did not answer." };
  }
  const raw = await response.text().catch(() => "");
  let data: unknown = null;
  const type = response.headers.get("content-type") ?? "";
  if (type.includes("text/event-stream")) {
    for (const line of raw.split(/\r?\n/)) {
      if (!line.startsWith("data:")) continue;
      try {
        data = JSON.parse(line.slice(5).trim());
      } catch {
        // Keep the last parseable message.
      }
    }
  } else {
    try {
      data = JSON.parse(raw);
    } catch {
      data = null;
    }
  }
  const body = (data ?? {}) as { result?: { tools?: unknown[] }; error?: { message?: string } | string };
  if (response.ok && Array.isArray(body.result?.tools)) return { ok: true, toolCount: body.result.tools.length };
  const rpcMessage = typeof body.error === "string" ? body.error : body.error?.message;
  const message = rpcMessage ?? (response.status === 401 ? "The key was not accepted." : response.status === 403 ? "The key has no MCP access." : `The server answered ${response.status}.`);
  return { ok: false, status: response.status, message };
}

/** Calls of the API used by the pages. */
export const api = {
  session: () => request<SessionResponse>("GET", "/api/v1/session"),
  login: (username: string, password: string) => request<SessionResponse>("POST", "/api/v1/session", { username, password }),
  logout: () => request<void>("DELETE", "/api/v1/session"),
  setup: (setupCode: string, username: string, password: string) => request<SessionResponse>("POST", "/api/v1/setup", { setupCode, username, password }),
  about: () => request<AboutResponse>("GET", "/api/v1/about"),
  overview: () => request<OverviewResponse>("GET", "/api/v1/overview"),
  docs: () => request<DocsResponse>("GET", "/api/v1/docs"),
  openapi: () => request<Record<string, unknown>>("GET", "/api/v1/openapi.json"),
  tools: () => request<ToolSummary[]>("GET", "/api/v1/tools"),
  cli: () => request<CliDocument>("GET", "/api/v1/cli"),
  mcpCatalog: () => request<McpCatalog>("GET", "/api/v1/mcp"),
  callTool: (name: string, args: Record<string, unknown>) => request<ToolCallResponse>("POST", `/api/v1/tools/${encodeURIComponent(name)}`, args),
  config: () => request<ConfigEntry[]>("GET", "/api/v1/config"),
  setConfig: (key: string, value: string) => request<ConfigEntry>("PUT", "/api/v1/config", { key, value }),
  credentials: () => request<CredentialEntry[]>("GET", "/api/v1/credentials"),
  setCredential: (name: string, value: string) => request<CredentialEntry>("PUT", "/api/v1/credentials", { name, value }),
  removeCredential: (name: string) => request<void>("DELETE", `/api/v1/credentials/${encodeURIComponent(name)}`),
  tokens: () => request<TokenListResponse>("GET", "/api/v1/tokens"),
  createToken: (name: string, scopes: Scope[], expiresAt: string | null) => request<TokenCreateResponse>("POST", "/api/v1/tokens", { name, scopes, expiresAt }),
  revokeToken: (id: string) => request<void>("DELETE", `/api/v1/tokens/${encodeURIComponent(id)}`),
  testToken,
  oauthClients: () => request<OAuthClientListResponse>("GET", "/api/v1/oauth/clients"),
  revokeOAuthClient: (id: string) => request<void>("DELETE", `/api/v1/oauth/clients/${encodeURIComponent(id)}`),
  consentRequest: (id: string) =>
    request<{ requestId: string; clientId: string; clientName: string; registration: "dcr" | "cimd"; redirectHost: string; scopes: Scope[]; resource: string }>(
      "GET",
      `/oauth/authorize/request?request_id=${encodeURIComponent(id)}`,
    ),
  consent: (requestId: string, approve: boolean, scopes: Scope[]) => request<{ redirect: string }>("POST", "/oauth/authorize", { request_id: requestId, approve, scopes }),
};
