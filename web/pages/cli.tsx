/**
 * CLI (resource documentation): every command, argument and option of
 * the binary, generated from the same registry that feeds --help and
 * --opencli, so a new parameter shows up here without a web change.
 * Filter by command path or description.
 */
import { useMemo, useState } from "react";
import { Search, Terminal } from "lucide-react";
import { Badge, Card } from "../components/ui/badge";
import { Field, Input } from "../components/ui/input";
import { EmptyState, Skeleton } from "../components/ui/skeleton";
import { ErrorBanner, Page, useLoad } from "../components/app/page";
import { api, type CliCommand } from "../lib/api";

interface Row {
  path: string;
  command: CliCommand;
}

function flatten(command: CliCommand, prefix: string, out: Row[]): Row[] {
  const path = prefix ? `${prefix} ${command.name}` : command.name;
  out.push({ path, command });
  for (const sub of command.commands ?? []) flatten(sub, path, out);
  return out;
}

function ParamList({ title, items }: { title: string; items: Array<{ name: string; description?: string; meta?: string }> }) {
  if (items.length === 0) return null;
  return (
    <div className="flex flex-col gap-1">
      <span className="text-meta font-semibold text-muted-foreground uppercase">{title}</span>
      <ul className="flex flex-col gap-1">
        {items.map((item) => (
          <li key={item.name} className="flex flex-wrap items-baseline gap-x-2 text-body">
            <code className="font-mono text-code font-medium">{item.name}</code>
            {item.meta ? <Badge tone="outline">{item.meta}</Badge> : null}
            {item.description ? <span className="text-muted-foreground">{item.description}</span> : null}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** CLI documentation page. */
export function CliPage() {
  const { data, error, reload } = useLoad(api.cli);
  const [query, setQuery] = useState("");
  const rows = useMemo(() => (data ? flatten(data.command, "", []) : []), [data]);
  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return rows;
    return rows.filter((r) => r.path.toLowerCase().includes(q) || r.command.description.toLowerCase().includes(q));
  }, [rows, query]);
  const root = data?.command;

  return (
    <Page title="CLI" description="Every command and parameter of the binary, generated from the registry. The same content feeds --help and --opencli.">
      {error ? <ErrorBanner message={error} onRetry={reload} /> : null}
      {!data ? (
        <Skeleton className="h-96" />
      ) : (
        <div className="flex flex-col gap-6">
          <Field label="Filter commands">
            <span className="relative block">
              <Search aria-hidden className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="config set, --json, credentials…" className="pl-9" />
            </span>
          </Field>

          {root?.options?.length ? (
            <Card className="flex flex-col gap-3 p-4">
              <span className="flex items-center gap-2 font-medium">
                <Terminal aria-hidden className="size-4" /> Global options
              </span>
              <ParamList
                title="Available on every command"
                items={root.options.map((o) => ({
                  name: [o.name, ...(o.aliases ?? [])].join(" "),
                  description: o.description,
                  meta: o.arguments?.length ? `<${o.arguments.map((a) => a.name).join(" ")}>` : undefined,
                }))}
              />
            </Card>
          ) : null}

          <span className="text-meta text-muted-foreground">
            {visible.length} of {rows.length} commands
          </span>
          {visible.length === 0 ? (
            <EmptyState title="No command matches" description="Try another part of the command path or a word from the description." />
          ) : (
            <ul className="flex flex-col gap-3">
              {visible.map(({ path, command }) => (
                <li key={path}>
                  <Card className="flex flex-col gap-3 p-4">
                    <code className="font-mono text-code font-semibold">{path}</code>
                    <p className="text-body text-muted-foreground">{command.description}</p>
                    <ParamList
                      title="Arguments"
                      items={(command.arguments ?? []).map((a) => ({
                        name: a.name,
                        description: a.description,
                        meta: a.required ? "required" : a.acceptedValues?.join(" | "),
                      }))}
                    />
                    <ParamList
                      title="Options"
                      items={(command.options ?? []).map((o) => ({
                        name: [o.name, ...(o.aliases ?? [])].join(" "),
                        description: o.description,
                        meta: o.arguments?.length ? `<${o.arguments.map((a) => a.name).join(" ")}>` : undefined,
                      }))}
                    />
                    {command.examples?.length ? (
                      <ParamList title="Examples" items={command.examples.map((e) => ({ name: e }))} />
                    ) : null}
                    {command.exitCodes?.length ? (
                      <span className="text-meta text-muted-foreground">Exit codes: {command.exitCodes.map((e) => e.code).join(", ")}</span>
                    ) : null}
                  </Card>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </Page>
  );
}
