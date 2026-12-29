# Changelog

Formato baseado em Keep a Changelog. Versões seguem SemVer.

## [Unreleased]

## [0.1.1] - 2026-12-29

### Corrigido

- O workflow de release grava as notas fora do repositório. Na 0.1.0 o GoReleaser recusava o arquivo solto e a release não saía.

## [0.1.0] - 2026-12-29

### Adicionado

- CLI em Go com o mesmo contrato do kit em Bun: saída em texto e envelope
  `--json`, options globais em qualquer posição, `--skill [topic]`,
  `--opencli`, completion e exit codes fixos.
- Servidor MCP via stdio com as tools `about`, `exit_codes`, `skill`,
  `config_list`, `config_get`, `credentials_status` e `doctor`, os
  resources `termfy://about`, `termfy://exit-codes`, `termfy://skill` e
  `termfy://skill/{topic}`, e o prompt `operate`.
- TUI com as abas Overview, Settings, Credentials, Docs e About, paleta de
  comandos, diálogos, mouse e tema só por slots ANSI e cores padrão do
  terminal.
- Configuração em `settings.toml` com migração do `settings.json` legado e
  cofre de credenciais com AES-256-GCM, trava de arquivo e gravação atômica.
- Stubs em `template/` para command, tool MCP, screen e banco SQLite com
  `modernc.org/sqlite`, migrations embutidas, cópia
  `data.db.v<versão>.bak` e recusa de banco mais novo, compilados com a
  build tag `termfytemplate`.
- Ferramentas `tools/init`, `tools/checkdocs`, `tools/checkskills` e
  `tools/checkagents`, com as mesmas conferências do kit em Bun.
- `Makefile` com `validate`, `.goreleaser.yaml` com GoReleaser 2.20.7 e
  workflows de CI e release no GitHub Actions.
- Lista `[[links]]` no `termfy.toml`, exibida no `about` em texto, em
  `--json` e na tool MCP, e na aba About da TUI. O `init` herda a lista e
  `--no-links` grava a lista vazia.

### Fora desta versão

- Modo web (`serve`, API HTTP, MCP por HTTP e OAuth), que fica para a
  versão seguinte. Quem precisa dele hoje usa o kit em Bun.
