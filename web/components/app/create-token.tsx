/**
 * Guided API token creation (spec 0005): a three-step dialog that starts
 * from where the token will be used, suggests name, access and validity,
 * and ends with the generated key shown once next to the ready client
 * configuration. The key lives only in this dialog state and leaves memory
 * when the dialog closes; it is never typed by the person.
 */
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from "react";
import { motion } from "motion/react";
import { Blocks, Check, CodeXml, Copy, FileTerminal, Terminal, Workflow } from "lucide-react";
import { Button } from "../ui/button";
import { Dialog, DialogContent } from "../ui/dialog";
import { Field, Input } from "../ui/input";
import { Select } from "../ui/select";
import { ErrorBanner } from "./page";
import { toast } from "./toast";
import { api, ApiError, testToken, type OverviewResponse, type TokenCreateResponse } from "../../lib/api";
import { copyText } from "../../lib/clipboard";
import { easeOut } from "../../lib/motion";
import {
  ACCESS_LEVELS,
  EXPIRY_OPTIONS,
  TOKEN_USES,
  configBlocks,
  configNote,
  expiryDateLabel,
  expiryISO,
  freeName,
  isLocalAddress,
  levelToScopes,
  type AccessLevel,
  type ExpiryDays,
  type TokenUseId,
} from "../../lib/token-guide";
import { cn } from "../../lib/utils";

const USE_ICONS: Record<TokenUseId, typeof Terminal> = {
  "claude-code": Terminal,
  codex: CodeXml,
  n8n: Workflow,
  "script-ci": FileTerminal,
  other: Blocks,
};

const STEP_TITLES = ["Where will you use it?", "Access", "Connect"] as const;

interface Draft {
  name: string;
  edited: boolean;
  level: AccessLevel;
  expiryDays: ExpiryDays;
}

/** Long value in its own block: wraps or scrolls inside, never truncated. */
function CodeBlock({ label, value, marksKey, onKeyCopied }: { label: string; value: string; marksKey?: boolean; onKeyCopied?: () => void }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await copyText(value);
      setCopied(true);
      if (marksKey) onKeyCopied?.();
      toast(`${label} copied`, "ok");
      setTimeout(() => setCopied(false), 1600);
    } catch {
      toast("The browser refused the clipboard. Select the text and copy it.", "error");
    }
  };
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <span className="text-meta font-medium">{label}</span>
      <div className="flex min-w-0 items-start gap-2 rounded-md border border-border bg-muted/60 p-2 pl-3">
        <pre
          tabIndex={0}
          onCopy={() => marksKey && onKeyCopied?.()}
          className="min-w-0 flex-1 overflow-x-auto py-1.5 font-mono text-code whitespace-pre-wrap [overflow-wrap:anywhere] select-text focus-visible:outline-2 focus-visible:outline-ring"
        >
          {value}
        </pre>
        <Button size="sm" variant="ghost" onClick={copy} aria-label={`Copy ${label}`} className="shrink-0">
          {copied ? <Check aria-hidden /> : <Copy aria-hidden />}
          <span className="hidden sm:inline">{copied ? "Copied" : "Copy"}</span>
        </Button>
      </div>
    </div>
  );
}

/** One selectable card of a real radio group (arrows move, Enter advances). */
function RadioCard({ name, checked, onChange, onEnter, onAdvance, icon: Icon, title, detail }: {
  name: string;
  checked: boolean;
  onChange: () => void;
  onEnter?: () => void;
  /** Mouse choice advances at once; keyboard arrows only select. */
  onAdvance?: () => void;
  icon?: typeof Terminal;
  title: string;
  detail: string;
}) {
  return (
    <label
      className="block min-w-0 cursor-pointer"
      onClick={(event) => {
        if (onAdvance && event.detail > 0) onAdvance();
      }}
    >
      <input
        type="radio"
        name={name}
        checked={checked}
        onChange={onChange}
        onKeyDown={(event) => {
          if (event.key === "Enter" && onEnter) {
            event.preventDefault();
            onEnter();
          }
        }}
        className="peer sr-only"
      />
      <span
        className={cn(
          "flex min-w-0 items-start gap-3 rounded-lg border border-border bg-card px-3 py-3 shadow-raised transition-[border-color,background-color] duration-(--dur-micro)",
          "peer-checked:border-primary peer-checked:bg-accent",
          "peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring",
        )}
      >
        {Icon ? <Icon className="mt-0.5 size-5 shrink-0 text-accent-foreground" aria-hidden /> : null}
        <span className="flex min-w-0 flex-col gap-0.5">
          <span className="text-body font-medium">{title}</span>
          <span className="text-meta text-muted-foreground text-pretty">{detail}</span>
        </span>
      </span>
    </label>
  );
}

/** Three-step dialog behind `New token` on the tokens page. */
export function CreateTokenDialog({ open, onOpenChange, onCreated, tokenNames }: {
  open: boolean;
  onOpenChange: (value: boolean) => void;
  onCreated: () => void;
  tokenNames: string[];
}) {
  const [step, setStep] = useState<1 | 2 | 3>(1);
  const [useId, setUseId] = useState<TokenUseId | null>(null);
  const [name, setName] = useState("");
  const [nameEdited, setNameEdited] = useState(false);
  const [level, setLevel] = useState<AccessLevel>("read-change");
  const [expiryDays, setExpiryDays] = useState<ExpiryDays>(90);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<TokenCreateResponse | null>(null);
  const [keyCopied, setKeyCopied] = useState(false);
  const [confirmClose, setConfirmClose] = useState(false);
  const [overview, setOverview] = useState<OverviewResponse | null>(null);
  const [test, setTest] = useState<{ kind: "idle" | "busy" | "ok" | "error"; message: string }>({ kind: "idle", message: "" });
  const drafts = useRef<Partial<Record<TokenUseId, Draft>>>({});
  const opener = useRef<HTMLElement | null>(null);
  const stepFocus = useRef<HTMLDivElement>(null);
  const scrollBox = useRef<HTMLDivElement>(null);
  const nameInput = useRef<HTMLInputElement>(null);

  const reset = () => {
    setStep(1);
    setUseId(null);
    setName("");
    setNameEdited(false);
    setLevel("read-change");
    setExpiryDays(90);
    setError(null);
    setCreated(null);
    setKeyCopied(false);
    setConfirmClose(false);
    setTest({ kind: "idle", message: "" });
    drafts.current = {};
  };

  const close = () => {
    reset();
    onOpenChange(false);
    // Radix returns focus to its trigger; this dialog is opened from page
    // buttons outside the dialog tree, so return it by hand.
    requestAnimationFrame(() => opener.current?.focus());
  };

  const requestClose = () => {
    // A request in flight still brings the key: closing now would lose it.
    if (busy) return;
    // Escape and the close button on the confirmation go back to the key.
    if (confirmClose) return setConfirmClose(false);
    if (step === 3 && created && !keyCopied) {
      setConfirmClose(true);
      return;
    }
    close();
  };

  const loadOverview = () => void api.overview().then(setOverview).catch(() => setOverview(null));

  useEffect(() => {
    if (open) {
      opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      loadOverview();
    }
  }, [open]);

  // Focus the step heading or first field on every step change, so the
  // keyboard and the screen reader land on the new step (`aria-live` below).
  useEffect(() => {
    if (!open || confirmClose) return;
    const timer = setTimeout(() => {
      if (step === 2 && nameInput.current) {
        nameInput.current.focus({ preventScroll: true });
        if (!nameEdited && name) nameInput.current.select();
      } else {
        stepFocus.current?.focus({ preventScroll: true });
      }
      // Keep the step top (label and progress) in view at small heights;
      // the frame delay wins over the scroll the focus call may request.
      requestAnimationFrame(() => {
        if (scrollBox.current) scrollBox.current.scrollTop = 0;
      });
    }, 30);
    return () => clearTimeout(timer);
  }, [open, step, confirmClose]); // eslint-disable-line react-hooks/exhaustive-deps

  const applyUse = (id: TokenUseId) => {
    const saved = drafts.current[id];
    if (saved) {
      setName(saved.name);
      setNameEdited(saved.edited);
      setLevel(saved.level);
      setExpiryDays(saved.expiryDays);
    } else {
      const use = TOKEN_USES.find((item) => item.id === id)!;
      setName(freeName(use.suggestedName, tokenNames));
      setNameEdited(false);
      setLevel(use.level);
      setExpiryDays(use.expiryDays);
    }
    setUseId(id);
    setError(null);
  };

  const goToAccess = (id: TokenUseId) => {
    applyUse(id);
    setStep(2);
  };

  const backToUses = () => {
    if (useId) drafts.current[useId] = { name, edited: nameEdited, level, expiryDays };
    setStep(1);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim()) return setError("Give the token a name that says where it is used.");
    setBusy(true);
    setError(null);
    try {
      const result = await api.createToken(name.trim(), levelToScopes(level), expiryISO(expiryDays));
      setCreated(result);
      setStep(3);
      onCreated();
    } catch (e) {
      // Stay on step 2 with what was typed and the error on top.
      setError(e instanceof ApiError ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const runTest = async () => {
    if (!created) return;
    setTest({ kind: "busy", message: "" });
    const result = await testToken(created.token);
    if (result.ok) {
      setTest({ kind: "ok", message: `The key works. It can see ${result.toolCount} ${result.toolCount === 1 ? "tool" : "tools"}.` });
    } else {
      const hint = result.status === 401
        ? "Check that the key was copied in full and has not been revoked, then try again."
        : result.status === 403
          ? "This key has no MCP access. Create a new key with at least Read only."
          : "Check that the server is still running, then try again.";
      setTest({ kind: "error", message: `${result.message} ${hint}` });
    }
  };

  const onDialogKey = (event: KeyboardEvent) => {
    if (event.key === "Enter" && step === 1 && useId && (event.target as HTMLElement).closest('input[type="radio"]')) {
      event.preventDefault();
      goToAccess(useId);
    }
  };

  const blocks = created && overview ? configBlocks(useId ?? "other", { bin: overview.about.bin, mcpUrl: overview.server.mcpUrl, token: created.token }) : [];
  const note = configNote(useId ?? "other");
  const localOnly = overview ? isLocalAddress(overview.server.publicUrl || overview.server.mcpUrl) : false;
  const dialogTitle = confirmClose ? "Close without copying the key?" : step === 3 && created ? `"${created.info.name}" is ready` : "New token";
  const dialogDescription = confirmClose
    ? "The key is shown only once and will not appear again. Close only if you saved it somewhere safe."
    : step === 1
      ? "Start from where the key will be used. The name and the settings are suggested for you."
      : step === 2
        ? "Check the name, what the key may do and how long it lasts."
        : "Use the key in the client with the configuration below.";

  return (
    <Dialog open={open} onOpenChange={(value) => (value ? onOpenChange(true) : requestClose())}>
      <DialogContent
        title={dialogTitle}
        description={dialogDescription}
        className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-hidden sm:max-h-[85dvh]"
        footer={
          confirmClose ? (
            <>
              <Button onClick={() => setConfirmClose(false)}>Go back to the key</Button>
              <Button variant="destructive" onClick={close}>Close anyway</Button>
            </>
          ) : step === 1 ? (
            <>
              <Button onClick={close}>Cancel</Button>
              <Button variant="primary" disabled={!useId} onClick={() => useId && goToAccess(useId)}>Continue</Button>
            </>
          ) : step === 2 ? (
            <>
              <Button onClick={backToUses}>Back</Button>
              <Button variant="primary" loading={busy} onClick={() => (document.getElementById("create-token-form") as HTMLFormElement | null)?.requestSubmit()}>Create token</Button>
            </>
          ) : (
            <Button variant="primary" onClick={requestClose}>Done</Button>
          )
        }
      >
        {confirmClose ? (
          <p className="text-body text-muted-foreground">If you close now without copying, no client can use this token and it can only be revoked.</p>
        ) : (
          <div ref={scrollBox} className="flex min-h-0 flex-col gap-4 overflow-y-auto pr-0.5" onKeyDown={onDialogKey}>
            <p aria-live="polite" className="sr-only">{`Step ${step} of 3: ${STEP_TITLES[step - 1]}`}</p>
            <ol className="flex flex-wrap items-center gap-x-2 gap-y-1" aria-label="Progress">
              {STEP_TITLES.map((title, index) => {
                const current = step === index + 1;
                const done = step > index + 1;
                return (
                  <li key={title} aria-current={current ? "step" : undefined} className={cn("flex items-center gap-2 text-meta", current ? "font-medium text-foreground" : "text-muted-foreground")}>
                    <span aria-hidden className={cn("inline-flex size-6 items-center justify-center rounded-full text-label font-semibold", current || done ? "bg-accent text-accent-foreground" : "bg-muted text-muted-foreground")}>
                      {done ? <Check className="size-3.5" /> : index + 1}
                    </span>
                    {title.replace("Where will you use it?", "Where")}
                    {index < 2 ? <span aria-hidden className="text-muted-foreground">/</span> : null}
                  </li>
                );
              })}
            </ol>
            <motion.div
              key={step}
              ref={stepFocus}
              tabIndex={-1}
              initial={{ opacity: 0, x: 8 }}
              animate={{ opacity: 1, x: 0 }}
              transition={{ duration: 0.18, ease: easeOut }}
              className="flex min-w-0 flex-col gap-4 outline-none"
            >
              {step === 1 ? (
                <fieldset className="flex min-w-0 flex-col gap-2">
                  <legend className="mb-1 text-body font-medium">Where will you use it?</legend>
                  <div className="grid grid-cols-1 gap-2">
                    {TOKEN_USES.map((use) => (
                      <RadioCard
                        key={use.id}
                        name="token-use"
                        title={use.title}
                        detail={use.detail}
                        icon={USE_ICONS[use.id]}
                        checked={useId === use.id}
                        onChange={() => applyUse(use.id)}
                        onEnter={() => goToAccess(use.id)}
                        onAdvance={() => goToAccess(use.id)}
                      />
                    ))}
                  </div>
                  <p className="text-meta text-muted-foreground">Use the arrow keys to choose, then press Enter to continue.</p>
                </fieldset>
              ) : null}
              {step === 2 ? (
                <form id="create-token-form" onSubmit={submit} className="flex min-w-0 flex-col gap-4" noValidate>
                  {error ? <ErrorBanner message={error} /> : null}
                  <Field label="Name" htmlFor="token-name" description="Where this token is used. The suggested name is selected, so you can type over it.">
                    <Input
                      id="token-name"
                      ref={nameInput}
                      value={name}
                      aria-invalid={Boolean(error && !name.trim()) || undefined}
                      onChange={(event) => { setName(event.target.value); setNameEdited(true); }}
                    />
                  </Field>
                  <fieldset className="flex min-w-0 flex-col gap-2">
                    <legend className="mb-1 text-body font-medium">Access</legend>
                    <div className="grid grid-cols-1 gap-2">
                      {ACCESS_LEVELS.map((item) => (
                        <RadioCard key={item.id} name="token-level" title={item.title} detail={item.detail} checked={level === item.id} onChange={() => setLevel(item.id)} />
                      ))}
                    </div>
                    {level === "full" ? (
                      <p className="rounded-md bg-warning-soft px-3 py-2 text-meta text-warning-foreground">Whoever has this key can manage tokens, settings and credentials. Share it only with tools you trust with the whole server.</p>
                    ) : null}
                  </fieldset>
                  <Field label="Expires" htmlFor="token-expiry" description={expiryDays === 0 ? "This key stays valid until you revoke it." : `Expires on ${expiryDateLabel(expiryDays)}.`}>
                    <Select
                      id="token-expiry"
                      value={String(expiryDays)}
                      onValueChange={(value) => setExpiryDays(Number(value) as ExpiryDays)}
                      options={EXPIRY_OPTIONS.map((option) => ({ value: String(option.days), label: option.label }))}
                    />
                  </Field>
                </form>
              ) : null}
              {step === 3 && created ? (
                <div className="flex min-w-0 flex-col gap-4">
                  <p role="alert" className="rounded-md bg-warning-soft px-3 py-2 text-meta text-warning-foreground">Save this key now. It is shown only this once and cannot be seen again.</p>
                  <CodeBlock label="API token" value={created.token} marksKey onKeyCopied={() => setKeyCopied(true)} />
                  {blocks.map((block) => (
                    <CodeBlock key={block.label} label={block.label} value={block.value} marksKey={block.value.includes(created.token)} onKeyCopied={() => setKeyCopied(true)} />
                  ))}
                  {note ? <p className="text-body text-pretty">{note}</p> : null}
                  {!overview ? <ErrorBanner message="The client configuration did not load. The key above is valid." onRetry={loadOverview} /> : null}
                  {localOnly ? (
                    <p className="rounded-md bg-warning-soft px-3 py-2 text-meta text-warning-foreground">
                      This address is on this computer, so another computer cannot reach the server. Set the{" "}
                      <a href="/settings#public-address" target="_blank" rel="noreferrer" className="font-medium underline underline-offset-4 hover:opacity-80 focus-visible:outline-2 focus-visible:outline-ring">Public address</a>{" "}
                      in Settings before using the key elsewhere.
                    </p>
                  ) : null}
                  <div className="flex min-w-0 flex-col gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <Button loading={test.kind === "busy"} onClick={runTest}>Test the key</Button>
                      {test.kind === "ok" ? <span className="text-meta text-success-foreground">{test.message}</span> : null}
                    </div>
                    {test.kind === "error" ? <p role="alert" className="text-meta text-danger-foreground">{test.message}</p> : null}
                    <p aria-live="polite" className="sr-only">{test.kind === "ok" || test.kind === "error" ? test.message : ""}</p>
                  </div>
                </div>
              ) : null}
            </motion.div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

