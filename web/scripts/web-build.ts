/**
 * Production build of the embedded web app.
 *
 * Bundles `web/index.html` with the Bun bundler and Tailwind 4
 * (`bun-plugin-tailwind`) into `internal/web/dist/`, without source maps:
 * `index.html` keeps its name so the server answers it for every client
 * route; scripts, styles and images get content hashes under `assets/`,
 * cached for a year. The Go binary embeds the result with `go:embed`, so
 * projects created from the template build with `go build` alone, with no
 * Node or Bun at build time. URLs are absolute (`publicPath: "/"`) because
 * `index.html` answers nested routes.
 *
 * The build stamps `index.html` with the SHA-256 of the web sources
 * (`<meta name="web-source-hash">`). `make web-check` recomputes that hash
 * in Go, without Bun, and reports a stale `dist/`.
 *
 * Usage: `bun run build` inside `web/` (`--outdir <dir>` to write
 * elsewhere). Prints one line per file with its size and exits non-zero on
 * failure.
 */
import { createHash } from "node:crypto";
import { readFileSync, readdirSync, statSync, writeFileSync } from "node:fs";
import { rm } from "node:fs/promises";
import { join, relative, resolve, sep } from "node:path";
import tailwind from "bun-plugin-tailwind";

const root = resolve(import.meta.dir, "..");
const kitRoot = resolve(root, "..");
const flag = process.argv.indexOf("--outdir");
const outdir = resolve(root, flag > 0 && process.argv[flag + 1] ? process.argv[flag + 1]! : join(kitRoot, "internal/web/dist"));

/**
 * SHA-256 of the web sources: every file under `web/` except
 * `node_modules/`, `tests/` and the root `package.json`, in sorted
 * relative-path order, each fed as `<path>\0<bytes>\0`. The package name
 * is the binary identity, which `tools/init` renames without a rebuild,
 * so it stays out of the hash; dependencies are covered by `bun.lock`.
 * `tools/checkweb` implements the same algorithm.
 */
export function webSourceHash(base: string): string {
  const files: string[] = [];
  const walk = (dir: string): void => {
    for (const name of readdirSync(dir).sort()) {
      if (name === "node_modules" || name === "tests") continue;
      const full = join(dir, name);
      if (statSync(full).isDirectory()) walk(full);
      else if (relative(base, full) !== "package.json") files.push(full);
    }
  };
  walk(base);
  const hash = createHash("sha256");
  for (const full of files.sort()) {
    hash.update(relative(base, full).split(sep).join("/"));
    hash.update("\0");
    hash.update(readFileSync(full));
    hash.update("\0");
  }
  return hash.digest("hex");
}

const sourceHash = webSourceHash(root);

await rm(outdir, { recursive: true, force: true });

const result = await Bun.build({
  entrypoints: [join(root, "index.html")],
  outdir,
  target: "browser",
  minify: true,
  sourcemap: "none",
  splitting: true,
  publicPath: "/",
  plugins: [tailwind],
  naming: { entry: "[name].[ext]", chunk: "assets/[name]-[hash].[ext]", asset: "assets/[name]-[hash].[ext]" },
  define: { "process.env.NODE_ENV": JSON.stringify("production") },
});

if (!result.success) {
  for (const log of result.logs) console.error(log);
  process.exit(1);
}

const indexPath = join(outdir, "index.html");
const indexHtml = readFileSync(indexPath, "utf8");
if (!indexHtml.includes('name="web-source-hash"')) {
  console.error("web build: index.html lost the web-source-hash meta tag");
  process.exit(1);
}
writeFileSync(indexPath, indexHtml.replace(/(<meta name="web-source-hash" content=")[^"]*(")/, `$1${sourceHash}$2`));

let total = 0;
for (const out of result.outputs.sort((a, b) => a.path.localeCompare(b.path))) {
  total += out.size;
  console.error(`${relative(kitRoot, out.path).padEnd(56)} ${(out.size / 1024).toFixed(1).padStart(9)} KiB`);
}
console.error(`web build: ${result.outputs.length} files, ${(total / 1024).toFixed(1)} KiB in ${relative(kitRoot, outdir) || "."}`);
console.error(`web build: source hash ${sourceHash}`);
