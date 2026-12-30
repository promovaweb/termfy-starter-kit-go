/**
 * Panel view of the embedded documentation. `--skill` and
 * GET /api/v1/docs carry the complete text, for agents; the panel already
 * renders the commands and options on /cli and the exit-code table on
 * /exit-codes, from the registry. This module drops those copies from the
 * Docs page. A heading that a derived project renamed is simply not
 * matched, and its content stays.
 */

/** Sections that only repeat the CLI page, dropped with their heading. */
const REPEATED_SECTIONS = new Set(["Options globais", "Commands do esqueleto", "Reference generated from the command registry"]);

/** Section whose first table repeats a page of the panel, and its link. */
const EXIT_CODES = { heading: "Exit codes", link: "[Exit codes](/exit-codes)" };

/** Removes from the documentation what other panel pages already show. */
export function panelDocs(markdown: string): string {
  const out: string[] = [];
  let fenced = false;
  let skipLevel = 0;
  let table: "none" | "pending" | "inside" = "none";
  for (const line of markdown.split("\n")) {
    if (line.startsWith("```")) fenced = !fenced;
    // `---` separates the topics joined by --skill: it ends a dropped
    // section, and the headings already separate the topics on the page.
    if (!fenced && line === "---") {
      skipLevel = 0;
      continue;
    }
    const heading = fenced ? null : /^(#{1,6})\s+(.+?)\s*$/.exec(line);
    if (heading) {
      const level = heading[1]!.length;
      if (skipLevel && level <= skipLevel) skipLevel = 0;
      if (!skipLevel && REPEATED_SECTIONS.has(heading[2]!)) skipLevel = level;
      table = heading[2] === EXIT_CODES.heading ? "pending" : "none";
    }
    if (skipLevel) continue;
    if (table !== "none" && !fenced && line.startsWith("|")) {
      if (table === "pending") out.push(EXIT_CODES.link);
      table = "inside";
      continue;
    }
    if (table === "inside") table = "none";
    out.push(line);
  }
  return out.join("\n");
}
