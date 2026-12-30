/**
 * Browser walkthrough of the embedded panel (Playwright, outside
 * `make validate`).
 *
 * Starts the compiled binary in a fresh temporary home on a free port,
 * then covers setup, login, API tokens, tools, the API console, settings,
 * the OAuth consent screen and logout in a real Chromium. It also visits
 * the overview at 1440, 768 and 360 px in the light and dark themes and
 * fails on horizontal overflow or on any browser console error.
 *
 * Usage:
 *   make build            (repository root, once)
 *   make web              (repository root, once: installs web/ packages)
 *   node tests/browser.mjs
 *
 * The binary name, title and home variable come from termfy.toml, so a
 * derived project never touches its real data folder.
 *
 * Environment: WEB_TEST_BIN (binary, default ../../dist/<bin>) and
 * WEB_CAPTURES (screenshot directory, default a new temporary one). The server is stopped by PID at the
 * end; one browser runs at a time.
 */
import { spawn } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const webRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const kitRoot = resolve(webRoot, "..");
const manifest = readFileSync(join(kitRoot, "termfy.toml"), "utf8");
const field = (name) => {
  const found = new RegExp(`^${name}\\s*=\\s*"([^"]+)"`, "m").exec(manifest);
  if (!found) throw new Error(`termfy.toml has no ${name}`);
  return found[1];
};
const binName = field("bin");
const title = field("title");
const envPrefix = binName.toUpperCase().replace(/[^A-Z0-9]/g, "_");
const bin = process.env.WEB_TEST_BIN ? resolve(process.env.WEB_TEST_BIN) : join(kitRoot, "dist", binName);
const captures = process.env.WEB_CAPTURES || mkdtempSync(join(tmpdir(), `${binName}-captures-`));
const USERNAME = "admin";
const PASSWORD = "browser-test-password";

if (!existsSync(bin)) {
  console.error(`binary not found: ${bin}\nrun \`make build\` at the repository root first`);
  process.exit(2);
}
mkdirSync(captures, { recursive: true });

const failures = [];
function check(label, ok, detail = "") {
  console.log(`${ok ? "PASS" : "FAIL"} ${label}${ok || !detail ? "" : `: ${detail}`}`);
  if (!ok) failures.push(label);
}

async function assertNoOverflow(page, label) {
  const overflow = await page.evaluate(() => {
    const el = document.documentElement;
    return el.scrollWidth - window.innerWidth;
  });
  // The page clips horizontal overflow, so cut content never widens it: look
  // for elements past the right edge that no inner scroller can reveal.
  const cut = await page.evaluate(() => {
    const scrolls = (el) => {
      for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) if (/auto|scroll|hidden/.test(getComputedStyle(p).overflowX)) return true;
      return false;
    };
    return [...document.querySelectorAll("main *")].filter((el) => el.getClientRects().length && el.getBoundingClientRect().right > window.innerWidth + 1 && !scrolls(el)).slice(0, 3).map((el) => `${el.tagName.toLowerCase()}: ${(el.textContent ?? "").slice(0, 40)}`);
  });
  check(`no cut content at ${label}`, cut.length === 0, cut.join(" | "));
  const squashed = await page.evaluate(() => [...document.querySelectorAll("main input, main select")].filter((el) => { const r = el.getBoundingClientRect(); return el.type !== "checkbox" && el.type !== "radio" && r.width > 60 && r.height > 0 && r.height < 24; }).map((el) => el.getAttribute("aria-label") || el.placeholder || el.name).slice(0, 3));
  check(`no squashed control at ${label}`, squashed.length === 0, squashed.join(" | "));
  check(`no horizontal overflow at ${label}`, overflow <= 1, `scrollWidth-innerWidth=${overflow}`);
}

// ---------------------------------------------------------------- server

const home = mkdtempSync(join(tmpdir(), `${binName}-browser-`));
const server = spawn(bin, ["serve", "--host", "127.0.0.1", "--port", "0"], {
  env: { ...process.env, [`${envPrefix}_HOME`]: home, [`${envPrefix}_MASTER_KEY`]: "" },
  stdio: ["ignore", "pipe", "pipe"],
});
let serverLog = "";
server.stderr.on("data", (chunk) => {
  serverLog += chunk.toString();
});
server.stdout.on("data", (chunk) => {
  serverLog += chunk.toString();
});

function waitForBanner() {
  return new Promise((resolvePromise, reject) => {
    const deadline = setTimeout(() => reject(new Error(`server banner timeout:\n${serverLog}`)), 20000);
    const tick = () => {
      const url = /serving on (http:\/\/127\.0\.0\.1:\d+)/.exec(serverLog)?.[1];
      const code = /enter the code ([A-Z0-9]+)/i.exec(serverLog)?.[1];
      if (url && code) {
        clearTimeout(deadline);
        resolvePromise({ url, code });
      } else {
        setTimeout(tick, 100);
      }
    };
    tick();
  });
}

let base = "";
let browser;
try {
  const banner = await waitForBanner();
  base = banner.url;
  const setupCode = banner.code;
  console.log(`server ${base} (pid ${server.pid}), home ${home}`);

  browser = await chromium.launch();
  const consoleErrors = [];
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, colorScheme: "light" });
  const page = await context.newPage();
  page.on("console", (msg) => {
    if (msg.type() === "error") consoleErrors.push(`${page.url()} :: ${msg.text()}`);
  });
  page.on("pageerror", (err) => consoleErrors.push(`${page.url()} :: ${err.message}`));
  const badResponses = [];
  page.on("response", (res) => { if (res.status() >= 400) { badResponses.push(`${res.status()} ${new URL(res.url()).pathname}`); } });
  const shot = (name) => page.screenshot({ path: join(captures, name), fullPage: false });

  // ------------------------------------------------------------- setup
  await page.goto(base + "/");
  await page.getByRole("heading", { name: "Create the first user" }).waitFor();
  check("setup screen is the first screen", (await page.title()) !== "");
  await page.fill("#code", setupCode);
  await page.fill("#username", USERNAME);
  await page.fill("#password", PASSWORD);
  await page.fill("#repeat", PASSWORD);
  await shot("01-setup-1440-light.png");
  await page.getByRole("button", { name: "Create user and sign in" }).click();
  await page.getByRole("heading", { name: "Confirm public address" }).waitFor();
  await page.getByRole("button", { name: "Skip" }).click();
  await page.getByRole("heading", { name: "Overview" }).waitFor();
  check("setup creates the user and opens the overview", true);
  check("document title comes from /api/v1/about", (await page.title()) === title, await page.title());
  await assertNoOverflow(page, "overview after setup");

  // ------------------------------------------------------------ tokens
  // Guided creation (spec 0005): pick the use, check the suggested access,
  // then copy and test the generated key. Closing without copying asks first.
  await context.grantPermissions(["clipboard-read", "clipboard-write"], { origin: base }).catch(() => undefined);
  const createGuidedToken = async (prefix, useName, typedName) => {
    await page.getByRole("button", { name: "New token" }).first().click();
    await page.getByRole("heading", { name: "New token" }).waitFor();
    await page.waitForTimeout(350);
    await shot(`${prefix}-where.png`);
    await page.getByText(useName, { exact: true }).click();
    await page.getByLabel("Name", { exact: true }).waitFor();
    await page.waitForTimeout(350);
    await shot(`${prefix}-access.png`);
    const suggested = await page.locator("#token-name").inputValue();
    if (typedName) await page.fill("#token-name", typedName);
    await page.getByRole("button", { name: "Create token" }).click();
    const finalName = typedName || suggested;
    await page.getByRole("heading", { name: `"${finalName}" is ready` }).waitFor();
    const tokenText = (await page.locator("pre").first().innerText()).trim();
    check(`guided token is shown once (${prefix})`, /^[a-z][a-z0-9-]*_[A-Za-z0-9]+/.test(tokenText), tokenText.slice(0, 12));
    await page.waitForTimeout(350);
    await shot(`${prefix}-connect.png`);
    return { tokenText, finalName };
  };
  await page.getByRole("link", { name: "API tokens", exact: true }).click();
  await page.getByRole("heading", { name: "API tokens" }).waitFor();
  const first = await createGuidedToken("02-token-1440-light", "n8n", "browser-e2e");
  // Close without copying: the dialog asks before losing the key.
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByRole("heading", { name: "Close without copying the key?" }).waitFor();
  check("closing without copying asks for confirmation", true);
  await page.getByRole("button", { name: "Go back to the key" }).click();
  await page.getByRole("button", { name: "Copy API token" }).click();
  await page.getByRole("button", { name: "Test the key" }).click();
  await page.getByText(/The key works\. It can see \d+ tools?\./).first().waitFor();
  check("guided token passes the MCP test", true);
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByRole("cell", { name: "browser-e2e" }).waitFor();
  check("token is listed after creation", true);
  // Same three steps in the dark theme at 1440 px.
  await page.evaluate(() => localStorage.setItem("web.theme", "dark"));
  await page.reload();
  await page.getByRole("heading", { name: "API tokens" }).waitFor();
  await createGuidedToken("02-token-1440-dark", "Claude Code");
  await page.getByRole("button", { name: "Copy API token" }).click();
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByRole("cell", { name: "claude-code" }).waitFor();
  // And at 360x640, where the dialog scrolls inside and keeps its buttons.
  await page.evaluate(() => localStorage.setItem("web.theme", "light"));
  await page.setViewportSize({ width: 360, height: 640 });
  await page.reload();
  await page.getByRole("heading", { name: "API tokens" }).waitFor();
  await createGuidedToken("02-token-360", "Something else", "phone-e2e");
  await assertNoOverflow(page, "token connect 360px");
  await page.getByRole("button", { name: "Copy API token" }).click();
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByRole("list", { name: "API tokens" }).getByText("phone-e2e", { exact: true }).waitFor();
  await page.setViewportSize({ width: 1440, height: 900 });

  // ------------------------------------------------------------- tools
  await page.getByRole("link", { name: "Tools", exact: true }).click();
  await page.getByRole("heading", { name: "Tools" }).waitFor();
  await page.getByLabel("Filter tools").fill("about");
  await page.waitForFunction(() => document.body.innerText.includes("about"));
  await page.locator("li", { hasText: "about" }).getByRole("button", { name: "Run" }).first().click();
  await page.locator('button[type="submit"]', { hasText: "Run" }).click();
  await page.getByText("Result").waitFor();
  const resultText = await page.locator("pre").last().innerText();
  check("tool run returns a result", resultText.includes(title) || resultText.length > 2, resultText.slice(0, 80));
  await shot("03-tool-result-1440-light.png");
  await page.keyboard.press("Escape");

  // ----------------------------------------------------------- console
  await page.getByRole("link", { name: "API console", exact: true }).click();
  await page.getByRole("heading", { name: "API console" }).waitFor();
  await page.waitForFunction(() => {
    const input = document.querySelector('input[aria-label="Path"]');
    return input && input.value.includes("/api/v1/");
  });
  await page.getByRole("button", { name: "Send" }).click();
  await page.getByRole("heading", { name: "Response" }).waitFor();
  const responseText = await page.locator("main").innerText();
  check("API console answers 200", /\b200\b/.test(responseText));
  await shot("04-console-1440-light.png");

  // ---------------------------------------------------------- settings
  await page.getByRole("link", { name: "Settings", exact: true }).click();
  await page.getByRole("heading", { name: "Settings" }).waitFor();
  await page.getByLabel("Filter settings").fill("server.trust_proxy");
  const trustProxy = page.getByRole("switch", { name: "server.trust_proxy" });
  await trustProxy.waitFor();
  const before = await trustProxy.getAttribute("data-state");
  await trustProxy.click();
  await page.getByText("server.trust_proxy saved").waitFor();
  const after = await trustProxy.getAttribute("data-state");
  check("settings switch saves through the API", before !== after, `${before} -> ${after}`);
  await shot("05-settings-1440-light.png");

  // ------------------------------------------------------ OAuth consent
  const redirectUri = `${base}/callback`;
  const registration = await fetch(`${base}/oauth/register`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ client_name: "Browser E2E", redirect_uris: [redirectUri] }),
  });
  const client = await registration.json();
  check("OAuth client registration answers", registration.status === 201 || registration.status === 200, String(registration.status));
  const verifier = randomBytes(32).toString("base64url");
  const challenge = createHash("sha256").update(verifier).digest("base64url");
  const authorize = new URL(`${base}/oauth/authorize`);
  authorize.search = new URLSearchParams({
    client_id: client.client_id,
    response_type: "code",
    redirect_uri: redirectUri,
    code_challenge: challenge,
    code_challenge_method: "S256",
    resource: `${base}/mcp`,
    scope: "read write",
    state: "test-state",
  }).toString();
  await page.goto(authorize.toString());
  await page.getByRole("heading", { name: /Allow Browser E2E/ }).waitFor();
  check("OAuth consent shows the client name", true);
  await shot("06-consent-1440-light.png");
  await page.getByRole("button", { name: "Allow" }).click();
  await page.waitForURL(/\/callback\?/);
  const callback = new URL(page.url());
  check("consent redirects with an authorization code", Boolean(callback.searchParams.get("code")) && callback.searchParams.get("state") === "test-state", page.url());
  const tokenResponse = await fetch(`${base}/oauth/token`, {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({
      grant_type: "authorization_code",
      code: callback.searchParams.get("code"),
      redirect_uri: redirectUri,
      client_id: client.client_id,
      code_verifier: verifier,
      resource: `${base}/mcp`,
    }),
  });
  const tokens = await tokenResponse.json().catch(() => ({}));
  check("authorization code exchanges for tokens", tokenResponse.status === 200 && Boolean(tokens.access_token), String(tokenResponse.status));

  // ------------------------------------------------------------- logout
  await page.goto(base + "/");
  await page.getByRole("heading", { name: "Overview" }).waitFor();
  await page.getByRole("button", { name: "Log out" }).click();
  await page.getByRole("heading", { name: "Sign in" }).waitFor();
  check("logout returns to the login screen", true);
  await shot("07-login-1440-light.png");

  // -------------------------------------------------------------- login
  await page.fill("#username", USERNAME);
  await page.fill("#password", PASSWORD);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("heading", { name: "Overview" }).waitFor();
  check("login opens the overview again", true);

  // ------------------------------------------- viewports and themes
  for (const theme of ["light", "dark"]) {
    await page.evaluate((choice) => localStorage.setItem("web.theme", choice), theme);
    for (const width of [1440, 768, 360]) {
      await page.setViewportSize({ width, height: width === 360 ? 740 : 900 });
      await page.goto(base + "/");
      await page.getByRole("heading", { name: "Overview" }).waitFor();
      const applied = await page.evaluate(() => document.documentElement.dataset.theme);
      check(`theme ${theme} applied at ${width}px`, applied === theme, String(applied));
      await assertNoOverflow(page, `overview ${width}px ${theme}`);
      await shot(`painel-${width}-${theme}.png`);
    }
  }

  // ------------------------------------------- every page on a phone
  await page.setViewportSize({ width: 360, height: 740 });
  await page.goto(base + "/");
  await page.getByRole("heading", { name: "Overview" }).waitFor();
  const paths = await page.evaluate(() => [...new Set([...document.querySelectorAll('nav a[href^="/"]')].map((a) => a.getAttribute("href")))]);
  check("the menu lists the pages", paths.length > 1, String(paths.length));
  for (const path of paths) {
    await page.goto(base + path);
    await page.waitForLoadState("networkidle");
    await page.waitForTimeout(400);
    await assertNoOverflow(page, `${path} 360px`);
  }

  check("no browser console errors", consoleErrors.length === 0, [...consoleErrors, ...badResponses].slice(0, 8).join(" | "));
  await context.close();
} catch (err) {
  failures.push(`walkthrough aborted: ${err.message}`);
  console.error(err);
} finally {
  if (browser) await browser.close().catch(() => undefined);
  if (server.pid) {
    try {
      process.kill(server.pid, "SIGTERM");
    } catch {
      // Already stopped.
    }
  }
}

if (failures.length) {
  console.error(`\nFAIL browser walkthrough: ${failures.length} problem(s)`);
  process.exit(1);
}
console.log(`\nPASS browser walkthrough; screenshots in ${captures}`);
