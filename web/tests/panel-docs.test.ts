import { readFileSync } from "node:fs";
import { describe, expect, test } from "bun:test";
import { panelDocs } from "../lib/panel-docs";

const sample = [
  "# CLI", "", "## Options globais", "", "| Option | Efeito |", "| --- | --- |", "| `--json` | JSON |", "",
  "## Saída", "", "| Kept | Table |", "| --- | --- |", "",
  "## Reference generated from the command registry", "", "### Global options", "", "```bash", "# comment", "---", "```", "",
  "---", "",
  "# Exit codes", "", "Intro.", "", "| Code | Name |", "| --- | --- |", "| 0 | `SUCCESS` |", "", "After.", "", "| Second | Table |",
].join("\n");

describe("panelDocs", () => {
  test("drops the repeated sections, the exit-code table and the separators", () => {
    expect(panelDocs(sample)).toBe([
      "# CLI", "",
      "## Saída", "", "| Kept | Table |", "| --- | --- |", "",
      "",
      "# Exit codes", "", "Intro.", "", "[Exit codes](/exit-codes)", "", "After.", "", "| Second | Table |",
    ].join("\n"));
  });

  test("keeps text without repeated content untouched", () => {
    const other = "# Guide\n\n## Usage\n\n| A | B |\n| --- | --- |\n| 1 | 2 |";
    expect(panelDocs(other)).toBe(other);
  });

  // The tests run from the repository root (go run ./tools/webbuild test).
  test("matches the headings of the documentation of the kit", () => {
    const cli = panelDocs(readFileSync("docs/cli.md", "utf8"));
    expect(cli.includes("| `--no-color` |")).toBe(false);
    expect(cli.includes("| `doctor` |")).toBe(false);
    expect(cli.includes("## Como adicionar um command")).toBe(true);
    const codes = panelDocs(readFileSync("docs/exit-codes.md", "utf8"));
    expect(codes.includes("| 130 |")).toBe(false);
    expect(codes.includes("## Em shell")).toBe(true);
  });
});
