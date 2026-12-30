/**
 * Exit codes (resource documentation): the fixed table of the binary,
 * from the same registry that feeds the CLI page, --help and the
 * exit_codes tool. 0 is success; like a normal Unix program.
 */
import { Badge, Card } from "../components/ui/badge";
import { Skeleton } from "../components/ui/skeleton";
import { ErrorBanner, Page, useLoad } from "../components/app/page";
import { api } from "../lib/api";

/** Exit codes documentation page. */
export function ExitCodesPage() {
  const { data, error, reload } = useLoad(api.cli);
  const codes = data?.command.exitCodes ?? [];

  return (
    <Page title="Exit codes" description="The fixed exit-code table of the binary. Scripts branch on the code; the family says what kind of failure happened.">
      {error ? <ErrorBanner message={error} onRetry={reload} /> : null}
      {!data ? (
        <Skeleton className="h-96" />
      ) : (
        <Card className="overflow-hidden">
          <table className="w-full text-left text-body">
            <thead>
              <tr className="border-b border-border text-meta text-muted-foreground uppercase">
                <th className="px-4 py-3 font-semibold">Code</th>
                <th className="px-4 py-3 font-semibold">Name</th>
                <th className="px-4 py-3 font-semibold">When it happens</th>
              </tr>
            </thead>
            <tbody>
              {codes.map((entry) => {
                const [name, ...rest] = entry.description.split(": ");
                return (
                  <tr key={entry.code} className="border-b border-border last:border-0">
                    <td className="px-4 py-3">
                      <Badge tone={entry.code === 0 ? "default" : "outline"}>
                        <span className="font-mono">{entry.code}</span>
                      </Badge>
                    </td>
                    <td className="px-4 py-3 font-mono text-code font-medium">{name}</td>
                    <td className="px-4 py-3 text-muted-foreground">{rest.join(": ")}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </Card>
      )}
      <p className="text-meta text-muted-foreground">
        Every command lists the codes it can return on the CLI page. Agents read the same table with the exit_codes tool.
      </p>
    </Page>
  );
}
