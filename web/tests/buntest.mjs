/**
 * Minimal bun:test replacement over node:test, so the panel tests run
 * without Bun: tools/webbuild bundles the *.test.ts files with esbuild,
 * aliasing "bun:test" to this module, and runs them with node --test.
 * Only the matchers the tests use are implemented.
 */
import assert from "node:assert";
import { describe as nodeDescribe, test as nodeTest } from "node:test";

export const describe = nodeDescribe;
export const test = nodeTest;
export const it = nodeTest;

function fail(message, actual, expected) {
  throw new assert.AssertionError({ message, actual, expected });
}

function makeExpect(actual, negated) {
  const check = (pass, label, expected) => {
    if (negated ? pass : !pass) fail(`expected ${JSON.stringify(actual)} ${negated ? "not " : ""}${label}`, actual, expected);
  };
  const api = {
    toBe: (expected) => check(Object.is(actual, expected), `to be ${JSON.stringify(expected)}`, expected),
    toEqual: (expected) => {
      try {
        assert.deepStrictEqual(actual, expected);
        check(true, "to equal", expected);
      } catch {
        check(false, `to equal ${JSON.stringify(expected)}`, expected);
      }
    },
    toContain: (expected) => check(typeof actual === "string" || Array.isArray(actual) ? actual.includes(expected) : false, `to contain ${JSON.stringify(expected)}`, expected),
    toBeNull: () => check(actual === null, "to be null", null),
    toBeUndefined: () => check(actual === undefined, "to be undefined", undefined),
    toBeTruthy: () => check(Boolean(actual), "to be truthy", true),
    toBeFalsy: () => check(!actual, "to be falsy", false),
    toHaveLength: (n) => check(actual?.length === n, `to have length ${n}`, n),
    toMatchObject: (expected) => {
      const matches = (a, e) => {
        if (e === null || typeof e !== "object") return Object.is(a, e);
        if (Array.isArray(e)) return Array.isArray(a) && e.every((item, i) => matches(a[i], item));
        return Object.entries(e).every(([k, v]) => matches(a?.[k], v));
      };
      check(matches(actual, expected), `to match object ${JSON.stringify(expected)}`, expected);
    },
    toThrow: () => {
      let threw = false;
      try {
        actual();
      } catch {
        threw = true;
      }
      check(threw, "to throw", "throw");
    },
  };
  Object.defineProperty(api, "not", { get: () => makeExpect(actual, !negated) });
  return api;
}

export function expect(actual) {
  return makeExpect(actual, false);
}
