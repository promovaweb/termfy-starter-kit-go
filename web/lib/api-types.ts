/**
 * JSON shapes of the HTTP API (`/api/v1`) shared by the server and the web
 * app. Types only: the Go server builds these objects and `web/` reads
 * them. Errors always use `ApiErrorBody`. The shapes match the Bun starter
 * kit contract, so a client that works with one kit works with the other.
 */

/** Permission levels. `admin` implies `write`, which implies `read`. */
export type Scope = "read" | "write" | "admin";

/** Public view of an API token (the secret is shown once, at creation). */
export interface ApiTokenInfo {
  id: string;
  name: string;
  /** First characters of the token, e.g. `mybin_ab12`, to recognize it. */
  prefix: string;
  scopes: Scope[];
  createdAt: string;
  lastUsedAt: string | null;
  /** ISO date, or null when the token never expires. */
  expiresAt: string | null;
}

/** Public view of an OAuth client and its active grant. */
export interface OAuthClientInfo {
  clientId: string;
  name: string;
  /** `dcr` for dynamic registration (RFC 7591), `cimd` for a metadata document URL. */
  registration: "dcr" | "cimd";
  redirectUris: string[];
  scopes: Scope[];
  createdAt: string;
  lastUsedAt: string | null;
  /** True while a refresh or access token is valid for this client. */
  connected: boolean;
}

/** Summary used by `server status` and the web overview. */
export interface AuthSummary {
  /** True while no web user exists: the server serves only the setup flow. */
  needsSetup: boolean;
  users: number;
  apiTokens: number;
  oauthClients: number;
  connectedClients: number;
}

/** Error body of every non-2xx response. */
export interface ApiErrorBody {
  error: { code: string; message: string; issues?: Array<{ path: string; message: string }> };
}

/** GET /api/v1/session */
export interface SessionResponse {
  authenticated: boolean;
  username: string | null;
  needsSetup: boolean;
}

/** POST /api/v1/setup  body */
export interface SetupRequest {
  setupCode: string;
  username: string;
  password: string;
}

/** POST /api/v1/session  body (login) */
export interface LoginRequest {
  username: string;
  password: string;
}

/** External link exposed by `/api/v1/about`. */
export interface AboutLink {
  label: string;
  url: string;
}

/** GET /api/v1/about */
export interface AboutResponse {
  bin: string;
  title: string;
  version: string;
  description: string;
  author: string;
  site: string;
  repository: string;
  links: AboutLink[];
  license: string;
}

/** GET /api/v1/overview: everything the home screen shows in one call. */
export interface OverviewResponse {
  about: AboutResponse;
  server: {
    publicUrl: string;
    mcpUrl: string;
    host: string;
    port: number;
    startedAt: string;
    /** True when `--public-url` was passed to `serve` and overrides `settings.toml`. */
    publicUrlLocked: boolean;
  };
  auth: AuthSummary;
  doctor: { ok: boolean; checks: Array<{ name: string; status: "ok" | "warn" | "fail"; detail: string }> };
  counts: { tools: number; resources: number; prompts: number; settings: number; credentials: number };
}

/** GET /api/v1/tools */
export interface ToolSummary {
  name: string;
  title?: string;
  description: string;
  /** JSON Schema of the input, generated from the tool definition. */
  inputSchema: Record<string, unknown>;
  /** True when the tool declares `readOnlyHint`; needs scope `read`, otherwise `write`. */
  readOnly: boolean;
}

/** POST /api/v1/tools/:name  body = tool arguments; response: */
export interface ToolCallResponse {
  isError: boolean;
  /** Text items of the MCP result, joined. */
  text: string;
  /** `structuredContent` of the MCP result, when present. */
  data?: unknown;
}

/** GET /api/v1/config */
export interface ConfigEntry {
  key: string;
  type: "string" | "number" | "boolean" | "enum";
  value: unknown;
  default: unknown;
  values?: string[];
  description: string;
}

/** PUT /api/v1/config  body */
export interface ConfigUpdateRequest {
  key: string;
  /** Text form, converted with the schema, same as `config set`. */
  value: string;
}

/** GET /api/v1/credentials: names and presence only, never values. */
export interface CredentialEntry {
  name: string;
  masked: string;
}

/** PUT /api/v1/credentials  body */
export interface CredentialSetRequest {
  name: string;
  value: string;
}

/** POST /api/v1/tokens  body */
export interface TokenCreateRequest {
  name: string;
  scopes: Scope[];
  /** ISO date or null. */
  expiresAt: string | null;
}

/** POST /api/v1/tokens  response: the token is shown once. */
export interface TokenCreateResponse {
  token: string;
  info: ApiTokenInfo;
}

/** GET /api/v1/tokens */
export type TokenListResponse = ApiTokenInfo[];

/** GET /api/v1/oauth/clients */
export type OAuthClientListResponse = OAuthClientInfo[];

/** GET /api/v1/docs: the embedded documentation (`--skill`) as Markdown. */
export interface DocsResponse {
  markdown: string;
}

/**
 * Route table of /api/v1 (method, path, minimum scope):
 *
 * | GET    | /api/v1/session            | public  |
 * | POST   | /api/v1/session            | public (login, sets cookie) |
 * | DELETE | /api/v1/session            | session |
 * | POST   | /api/v1/setup              | public while needsSetup |
 * | GET    | /api/v1/about              | public  |
 * | GET    | /api/v1/overview           | read    |
 * | GET    | /api/v1/doctor             | read    |
 * | GET    | /api/v1/docs               | read    |
 * | GET    | /api/v1/openapi.json       | public  |
 * | GET    | /api/v1/tools              | read    |
 * | POST   | /api/v1/tools/:name        | read or write (by readOnly) |
 * | GET    | /api/v1/config             | read    |
 * | PUT    | /api/v1/config             | admin   |
 * | GET    | /api/v1/credentials        | admin   |
 * | PUT    | /api/v1/credentials        | admin   |
 * | DELETE | /api/v1/credentials/:name  | admin   |
 * | GET    | /api/v1/tokens             | admin   |
 * | POST   | /api/v1/tokens             | admin   |
 * | DELETE | /api/v1/tokens/:id         | admin   |
 * | GET    | /api/v1/oauth/clients      | admin   |
 * | DELETE | /api/v1/oauth/clients/:id  | admin   |
 *
 * A web session has every scope. Writes from a session require the
 * `Origin` header to match the public URL (CSRF guard).
 */
export {};
