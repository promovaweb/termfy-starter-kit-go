/**
 * Logic of the API console: operations read from an OpenAPI document with
 * the shape the Go server publishes, example bodies the server schemas
 * accept, and a request that never leaves the server nor writes the token
 * in the curl.
 */
import { expect, test } from "bun:test";
import { fillPath, prettyBody, readOperations, requestProblem, sample, sampleBody, toCurl, type ConsoleRequest } from "../lib/console";

const body = (properties: Record<string, unknown>, required: string[]) => ({
  content: { "application/json": { schema: { type: "object", properties, required } } },
});
const op = (summary: string, scope: string, requestBody?: ReturnType<typeof body>) => ({
  summary,
  description: `Scope: ${scope}.`,
  ...(requestBody ? { requestBody } : {}),
});

const document = {
  paths: {
    "/api/v1/session": {
      post: op("Log in.", "public", body({ username: { type: "string" }, password: { type: "string" } }, ["username", "password"])),
    },
    "/api/v1/setup": {
      post: op("Create the first user.", "public while no user exists", body({ setupCode: { type: "string" }, username: { type: "string" }, password: { type: "string" } }, ["setupCode", "username", "password"])),
    },
    "/api/v1/overview": { get: op("Server overview.", "read") },
    "/api/v1/config": {
      put: op("Set one settings key.", "admin", body({ key: { type: "string" }, value: { type: "string" } }, ["key", "value"])),
    },
    "/api/v1/tokens": {
      post: op(
        "Create an API token.",
        "admin",
        body(
          { name: { type: "string" }, scopes: { type: "array", items: { type: "string", enum: ["read", "write", "admin"] } }, expiresAt: { anyOf: [{ type: "string" }, { type: "null" }] } },
          ["name", "scopes", "expiresAt"],
        ),
      ),
    },
    "/api/v1/tokens/{id}": { delete: op("Revoke an API token.", "admin") },
    "/api/v1/tools/note_add": {
      post: op("Adds a note.", "write", body({ text: { type: "string" }, tag: { type: "string" } }, ["text"])),
    },
  },
};

const operations = readOperations(document);
const byId = (id: string) => operations.find((o) => o.id === id)!;
const request = (over: Partial<ConsoleRequest> = {}): ConsoleRequest => ({ method: "GET", path: "/api/v1/about", body: null, auth: { kind: "session" }, ...over });

test("fixed routes and tools become operations with scope, parameters and body", () => {
  expect(byId("GET /api/v1/overview").scope).toBe("read");
  expect(byId("DELETE /api/v1/tokens/{id}").params).toEqual(["id"]);
  expect(byId("POST /api/v1/tools/note_add")).toMatchObject({ group: "Tools", scope: "write" });
  expect(JSON.parse(sampleBody(byId("POST /api/v1/tools/note_add"))!)).toEqual({ text: "" });
  expect(sampleBody(byId("GET /api/v1/overview"))).toBeNull();
});

test("every write with a body publishes the shape the server validates", () => {
  const keys = (id: string) => Object.keys(JSON.parse(sampleBody(byId(id))!)).sort();
  expect(keys("POST /api/v1/session")).toEqual(["password", "username"]);
  expect(keys("POST /api/v1/setup")).toEqual(["password", "setupCode", "username"]);
  expect(keys("PUT /api/v1/config")).toEqual(["key", "value"]);
  const token = JSON.parse(sampleBody(byId("POST /api/v1/tokens"))!) as Record<string, unknown>;
  expect(Object.keys(token).sort()).toEqual(["expiresAt", "name", "scopes"]);
  expect(token.expiresAt).toBeNull();
});

test("sample covers defaults, choices, nullable, arrays and scalars", () => {
  expect(sample({ type: "string", default: "x" })).toBe("x");
  expect(sample({ enum: ["a", "b"] })).toBe("a");
  expect(sample({ anyOf: [{ type: "string" }, { type: "null" }] })).toBeNull();
  expect(sample({ type: "array", items: { type: "integer" } })).toEqual([0]);
  expect(sample({ type: "boolean" })).toBe(false);
});

test("path parameters are encoded and the missing ones stop the request", () => {
  expect(fillPath("/api/v1/tokens/{id}", { id: "a/b" })).toBe("/api/v1/tokens/a%2Fb");
  expect(requestProblem(request({ path: fillPath("/api/v1/tokens/{id}", {}) }))).toContain("id");
  expect(requestProblem(request())).toBeNull();
});

test("requests stay on this server and invalid input is explained", () => {
  for (const path of ["https://example.com", "//example.com/x", "/\\example.com", "api", ""]) expect(requestProblem(request({ path }))).toContain("this server");
  expect(requestProblem(request({ method: "POST", body: "{" }))).toContain("JSON");
  expect(requestProblem(request({ auth: { kind: "token", token: " " } }))).toContain("token");
});

test("curl quotes the body and never carries the token", () => {
  const curl = toCurl(request({ method: "POST", path: "/api/v1/tools/note_add", body: `{"text":"it's"}`, auth: { kind: "token", token: "tf_secret" } }), "http://local");
  expect(curl).not.toContain("tf_secret");
  expect(curl).toContain("$API_TOKEN");
  expect(curl).toContain(`'{"text":"it'\\''s"}'`);
});

test("JSON bodies are indented and other bodies stay as they came", () => {
  expect(prettyBody('{"a":1}', "application/json")).toBe('{\n  "a": 1\n}');
  expect(prettyBody("plain", "text/plain")).toBe("plain");
});
