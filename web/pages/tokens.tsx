/**
 * API tokens (spec 0005): tokens for agents and automations that call
 * `/mcp` and `/api/v1`. Creation is guided by where the token will be used
 * (see `CreateTokenDialog`); the table and the revocation stay here.
 * Revoking asks for confirmation.
 */
import { useState } from "react";
import { KeyRound, Plus, Trash2 } from "lucide-react";
import { Badge, Card } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Dialog, DialogContent } from "../components/ui/dialog";
import { EmptyState, Skeleton } from "../components/ui/skeleton";
import { DataTable } from "../components/ui/table";
import { ErrorBanner, Page, useLoad, when } from "../components/app/page";
import { CreateTokenDialog } from "../components/app/create-token";
import { toast } from "../components/app/toast";
import { api, type ApiTokenInfo } from "../lib/api";

/** Tokens page. */
export function TokensPage() {
  const { data, error, reload } = useLoad(api.tokens);
  const [creating, setCreating] = useState(false);
  const [revoking, setRevoking] = useState<ApiTokenInfo | null>(null);
  const [busy, setBusy] = useState(false);

  const revoke = async () => {
    if (!revoking) return;
    setBusy(true);
    try {
      await api.revokeToken(revoking.id);
      toast(`Token "${revoking.name}" revoked`, "ok");
      setRevoking(null);
      reload();
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Page
      title="API tokens"
      description="Keys for agents and automations that call /mcp and /api/v1. Only their hashes are stored, in the encrypted vault."
      actions={<Button variant="primary" onClick={() => setCreating(true)}><Plus aria-hidden /> New token</Button>}
    >
      {error ? <ErrorBanner message={error} onRetry={reload} /> : null}
      {!data ? (
        <Skeleton className="h-48" />
      ) : data.length === 0 ? (
        <EmptyState icon={KeyRound} title="No tokens yet" description="Create one for each place that calls this server, so each can be revoked alone." action={<Button variant="primary" onClick={() => setCreating(true)}><Plus aria-hidden /> New token</Button>} />
      ) : (
        <Card className="overflow-hidden">
          <DataTable
            rows={data}
            rowKey={(t) => t.id}
            primaryKey="name"
            caption="API tokens"
            columns={[
              { key: "name", header: "Name", cell: (t) => <span className="font-medium">{t.name}</span>, sortValue: (t) => t.name },
              { key: "prefix", header: "Starts with", cell: (t) => <span className="font-mono text-code">{t.prefix}…</span>, hideOnMobile: true },
              { key: "scopes", header: "Permissions", cell: (t) => <span className="flex flex-wrap gap-1">{t.scopes.map((s) => <Badge key={s} tone={s === "admin" ? "accent" : "outline"}>{s}</Badge>)}</span> },
              { key: "used", header: "Last used", cell: (t) => when(t.lastUsedAt), sortValue: (t) => t.lastUsedAt ?? "", hideOnMobile: true },
              { key: "expires", header: "Expires", cell: (t) => (t.expiresAt ? when(t.expiresAt) : "never"), hideOnMobile: true },
              { key: "actions", header: "", align: "right", cell: (t) => <Button size="sm" variant="destructive-outline" onClick={() => setRevoking(t)}><Trash2 aria-hidden /> Revoke</Button> },
            ]}
          />
        </Card>
      )}
      <CreateTokenDialog open={creating} onOpenChange={setCreating} onCreated={reload} tokenNames={(data ?? []).map((token) => token.name)} />
      <Dialog open={revoking !== null} onOpenChange={(v) => !v && setRevoking(null)}>
        {revoking ? (
          <DialogContent
            title={`Revoke "${revoking.name}"?`}
            description="Every client using this token stops working at once. This cannot be undone."
            footer={<><Button onClick={() => setRevoking(null)}>Cancel</Button><Button variant="destructive" loading={busy} onClick={revoke}>Revoke token</Button></>}
          >
            {null}
          </DialogContent>
        ) : null}
      </Dialog>
    </Page>
  );
}
