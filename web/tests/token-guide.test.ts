/**
 * Guided token logic (spec 0005): the suggestion of each use, the free name,
 * the access levels and the configuration blocks, including the guarantee
 * that a token name with shell characters never enters a command.
 */
import { describe, expect, test } from "bun:test";
import {
  ACCESS_LEVELS,
  TOKEN_USES,
  configBlocks,
  configNote,
  expiryDateLabel,
  expiryISO,
  freeName,
  isLocalAddress,
  levelToScopes,
  scopesToLevel,
  serverOrigin,
  shellQuote,
  tokenEnvVar,
  tokenUse,
} from "../lib/token-guide";

const ctx = { bin: "termfy", mcpUrl: "https://example.com/mcp", token: "termfy_abc123" };
const now = new Date("2026-12-29T12:00:00.000Z");

describe("suggestions by use", () => {
  test("each use suggests the name, level and validity of the spec table", () => {
    const byId = Object.fromEntries(TOKEN_USES.map((use) => [use.id, use]));
    expect(byId["claude-code"]).toMatchObject({ suggestedName: "claude-code", level: "read-change", expiryDays: 90 });
    expect(byId["codex"]).toMatchObject({ suggestedName: "codex", level: "read-change", expiryDays: 90 });
    expect(byId["n8n"]).toMatchObject({ suggestedName: "n8n", level: "read-change", expiryDays: 365 });
    expect(byId["script-ci"]).toMatchObject({ suggestedName: "ci", level: "read-only", expiryDays: 90 });
    expect(byId["other"]).toMatchObject({ suggestedName: "", level: "read-only", expiryDays: 90 });
    expect(TOKEN_USES).toHaveLength(5);
  });

  test("the free name skips names that already exist", () => {
    expect(freeName("n8n", [])).toBe("n8n");
    expect(freeName("n8n", ["n8n"])).toBe("n8n-2");
    expect(freeName("n8n", ["n8n", "n8n-2", "other"])).toBe("n8n-3");
    expect(freeName("n8n", ["N8N"])).toBe("n8n-2");
    expect(freeName("", ["x"])).toBe("");
  });
});

describe("access levels and validity", () => {
  test("levels convert to scopes and back", () => {
    expect(levelToScopes("read-only")).toEqual(["read"]);
    expect(levelToScopes("read-change")).toEqual(["read", "write"]);
    expect(levelToScopes("full")).toEqual(["read", "write", "admin"]);
    expect(scopesToLevel(["read"])).toBe("read-only");
    expect(scopesToLevel(["read", "write"])).toBe("read-change");
    expect(scopesToLevel(["read", "write", "admin"])).toBe("full");
    expect(ACCESS_LEVELS.map((level) => level.id)).toEqual(["read-only", "read-change", "full"]);
  });

  test("validity becomes an ISO date, and never stays null", () => {
    expect(expiryISO(0, now)).toBeNull();
    expect(expiryISO(30, now)).toBe("2027-01-28T12:00:00.000Z");
    expect(expiryISO(90, now)).toBe("2027-03-29T12:00:00.000Z");
    expect(expiryDateLabel(0, now)).toBe("");
    expect(expiryDateLabel(90, now).includes("2027")).toBe(true);
  });
});

describe("configuration blocks", () => {
  test("Claude Code and Codex get the add commands with the real token", () => {
    expect(configBlocks("claude-code", ctx)).toEqual([
      { label: "Claude Code command", value: `claude mcp add --transport http termfy https://example.com/mcp --header "Authorization: Bearer termfy_abc123"` },
    ]);
    expect(configBlocks("codex", ctx)).toEqual([
      { label: "Set the token", value: "export TERMFY_API_TOKEN=termfy_abc123" },
      { label: "Codex command", value: "codex mcp add termfy --url https://example.com/mcp --bearer-token-env-var TERMFY_API_TOKEN" },
    ]);
    expect(tokenEnvVar("my-bin")).toBe("MY_BIN_API_TOKEN");
  });

  test("n8n gets the MCP Client Tool fields, a script gets curl, other gets header and JSON", () => {
    expect(configBlocks("n8n", ctx)).toEqual([
      { label: "Endpoint", value: "https://example.com/mcp" },
    ]);
    expect(configNote("n8n").includes("HTTP Streamable")).toBe(true);
    expect(configNote("n8n").includes("Bearer Auth")).toBe(true);
    expect(configNote("codex")).toBe("");
    expect(configBlocks("script-ci", ctx)).toEqual([
      { label: "Call the API", value: `curl -H "Authorization: Bearer termfy_abc123" https://example.com/api/v1/tools` },
    ]);
    const other = configBlocks("other", ctx);
    expect(other[0]).toEqual({ label: "Authorization header", value: "Authorization: Bearer termfy_abc123" });
    expect(JSON.parse(other[1].value)).toEqual({
      mcpServers: { termfy: { type: "http", url: "https://example.com/mcp", headers: { Authorization: "Bearer termfy_abc123" } } },
    });
  });

  test("a name with quotes, $ or a backtick never enters a command, and the URL is shell-escaped", () => {
    // The blocks are built without the name at all: no use can leak it.
    for (const use of TOKEN_USES) {
      const text = configBlocks(use.id, ctx).map((block) => block.value).join("\n");
      expect(text).not.toContain('"n8n');
      expect(text).not.toContain("$");
      expect(text).not.toContain("`");
    }
    expect(shellQuote("https://example.com/mcp")).toBe("https://example.com/mcp");
    expect(shellQuote("https://example.com/a b")).toBe("'https://example.com/a b'");
    expect(configBlocks("claude-code", { ...ctx, mcpUrl: "https://example.com/a b/mcp" })[0].value).toContain("'https://example.com/a b/mcp'");
    expect(tokenUse("n8n").title).toBe("n8n");
  });

  test("origin and local address come from the MCP URL", () => {
    expect(serverOrigin("https://example.com/mcp")).toBe("https://example.com");
    expect(isLocalAddress("http://127.0.0.1:8080/mcp")).toBe(true);
    expect(isLocalAddress("http://localhost:8080/mcp")).toBe(true);
    expect(isLocalAddress("https://example.com/mcp")).toBe(false);
  });
});
