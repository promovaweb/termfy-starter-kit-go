import { describe, expect, test } from "bun:test";
import { safeNext } from "../lib/router";

describe("safeNext", () => {
  test("accepts local paths with query and hash", () => {
    expect(safeNext("/tokens")).toBe("/tokens");
    expect(safeNext("/oauth/authorize?client_id=abc&state=1")).toBe("/oauth/authorize?client_id=abc&state=1");
    expect(safeNext("/settings#public-address")).toBe("/settings#public-address");
  });

  test("rejects open redirects and non-local URLs", () => {
    expect(safeNext(null)).toBe("/");
    expect(safeNext("")).toBe("/");
    expect(safeNext("https://evil.example/phish")).toBe("/");
    expect(safeNext("http://evil.example")).toBe("/");
    expect(safeNext("//evil.example/phish")).toBe("/");
    expect(safeNext("/\\evil.example/phish")).toBe("/");
    expect(safeNext("javascript:alert(1)")).toBe("/");
    expect(safeNext("evil.example/path")).toBe("/");
  });
});
