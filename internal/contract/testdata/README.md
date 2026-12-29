# Contract testdata

Este diretório guarda arquivos de referência usados pelos testes de contrato em
`internal/contract/` para garantir compatibilidade entre o kit Go e o kit Bun,
sem depender do Bun ou da pasta irmã durante `go test`.

## `bun-vault/`

Cofre cifrado gerado pelo kit Bun com valores fictícios (`credentials.json`,
`master.key` e `expected.json`), usado para testar a abertura cruzada do cofre.

## `bun-json/`

Saídas JSON de referência geradas pelo `termfy-starter-kit-bun` com `TERMFY_HOME`
temporário e `NO_COLOR=1`:

```bash
OUT="termfy-starter-kit-go/internal/contract/testdata/bun-json"
mkdir -p "$OUT"
TMP_HOME=$(mktemp -d "$HOME/.cache/tmp/termfy-bun-ref-XXXXXX")
trap 'rm -rf "$TMP_HOME"' EXIT

run_bun() {
  (cd termfy-starter-kit-bun && TERMFY_HOME="$TMP_HOME" NO_COLOR=1 bun run src/main.ts "$@") || true
}

run_bun --version --json > "$OUT/version.json"
run_bun about --json > "$OUT/about.json"
run_bun config list --json > "$OUT/config-list.json"
run_bun config get output.format --json > "$OUT/config-get.json"
run_bun config get does.not.exist --json > "$OUT/config-get-error.json"
run_bun config set output.colors false --json > "$OUT/config-set.json"
run_bun config unset output.colors --json > "$OUT/config-unset.json"
run_bun config path --json > "$OUT/config-path.json"
run_bun config schema --json > "$OUT/config-schema.json"
run_bun credentials status --json > "$OUT/credentials-status-empty.json"
printf 'secret-value-123456\n' | (cd termfy-starter-kit-bun && TERMFY_HOME="$TMP_HOME" NO_COLOR=1 bun run src/main.ts credentials set openai.api_key --stdin --json) > "$OUT/credentials-set.json"
run_bun credentials list --json > "$OUT/credentials-list.json"
run_bun credentials get openai.api_key --json > "$OUT/credentials-get-masked.json"
run_bun credentials get openai.api_key --reveal --json > "$OUT/credentials-get-reveal.json"
run_bun credentials get missing.key --json > "$OUT/credentials-get-missing.json"
run_bun credentials remove openai.api_key --json > "$OUT/credentials-remove.json"
run_bun credentials clear --yes --json > "$OUT/credentials-clear.json"
run_bun doctor --json > "$OUT/doctor.json"
run_bun skill reference --json > "$OUT/skill-reference.json"
run_bun --skill exit-codes --json > "$OUT/skill-exit-codes.json"
run_bun completion bash --json > "$OUT/completion-bash.json"
run_bun about --nothing --json > "$OUT/usage-error.json"
run_bun tui --json > "$OUT/tui-no-tty.json"
```
