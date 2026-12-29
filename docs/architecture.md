# Arquitetura

```text
termfy.toml               identidade e versão do binário
embed.go                  go:embed de termfy.toml e docs/*.md
main.go                   entry point: decide TUI, CLI ou help e chama os.Exit
internal/
  app/
    manifest.go           leitura de termfy.toml, identidade e créditos
    exitcodes.go          tabela de exit codes
    errors.go             *app.Error e atalhos Err*
  config/
    paths.go              ~/.<bin>/ e variáveis de ambiente
    settings.go           settings.toml, schema e migração do settings.json legado
    crypto.go             AES-256-GCM e master key
    credentials.go        cofre cifrado, trava de escrita e rotação de chave
  cli/
    registry.go           tipos Command, OptionDefinition, Context e Result
    parser.go             argv para command, arguments e options
    cobra.go              árvore Cobra montada a partir do registry
    runner.go             RunCLI: parse, options globais, dispatch e envelope JSON
    help.go               renderização do --help a partir do registry
    opencli.go            descrição OpenCLI 0.1 a partir do registry
    completion.go         scripts de completion para bash, zsh e fish
    format.go             cores, tabelas, seções e serialização JSON
    input.go              leitura de segredos sem eco e confirmações
    commands/             um arquivo por command e root.go
  skill/
    skill.go              docs/ embutida e referência gerada do registry
  mcpserver/              servidor MCP via stdio, tools, resources e prompts
  auth/                   usuários, tokens de API e OAuth 2.1 no cofre cifrado
  server/                 serve, API /api/v1, OpenAPI, MCP por HTTP e OAuth
  web/                    build do painel embutido por go:embed (dist/ versionado)
  tui/
    shell.go              model do Bubble Tea: cabeçalho, Menu, barra e foco
    screen.go             contrato Screen e Action
    context.go            Context das telas: diálogos, toasts, Async e clipboard
    canvas.go             grade de células, zonas de mouse e paradas de foco
    components.go         Panel, ScrollPanel, Table, ListPanel, StateView e outros
    overlays.go           Confirm, Prompt, Choose, Secret, paleta, ajuda e toasts
    theme.go              tema por slots ANSI e leitura da paleta (OSC 4, 10, 11)
    icons.go              conjuntos nerd, unicode e ascii
    markdown.go           Markdown pelo Glamour com cores de slot
    run.go                Start e preferências tui.*
    screens/              uma aba por arquivo: Overview, Settings, Credentials, Docs, About, Server, Access
    testdata/frames/      quadros de referência dos testes
  contract/               testes de contrato e compatibilidade do cofre
web/                      fontes React do painel, com build e testes próprios
tools/
  checkopencli/           confere se docs/opencli.json bate com o registry
  checkweb/               confere o hash das fontes de web/ contra internal/web/dist/
docs/                     documentação embutida no binário
```

## Fluxo de execução

1. `main.go` lê `os.Args[1:]`. Sem argumentos e com TTY, chama `commands.Run([]string{"tui"})`.
   Sem TTY, imprime o help e sai com exit code 2. Com argumentos, passa adiante.
2. `internal/cli/parser.go` caminha pela árvore do registry, separa options e
   arguments e valida contra as definições. Falhas viram `*app.Error` com
   `ExitUsage` (2).
3. `internal/cli/runner.go` monta a árvore Cobra a partir do registry, trata
   `--version`, `--opencli`, `--skill` e `--help`, e despacha o command.
4. O command devolve `cli.Result` (`Data`, `Text`/`TextFunc`, `Code`). O runner
   imprime texto ou o envelope JSON e devolve o exit code.
5. `main.go` encerra o processo com esse code.

## Regras de dependência

- `internal/app` não importa nenhum outro pacote interno.
- `internal/config` importa somente `internal/app`.
- `internal/cli` importa `internal/app` e `internal/config`.
- `internal/skill` importa `internal/app` e `internal/cli`.
- `internal/cli/commands` importa `internal/app`, `internal/config`,
  `internal/cli` e `internal/skill`. As funções de coleta (`AboutData`,
  `CollectDoctorChecks`) são reutilizadas pelo MCP e pela TUI.

## Idioma do código

Todo o código é em inglês: nomes de arquivos, identificadores, comentários,
mensagens do binário, commands, options, keys e campos do `--json`. A
documentação em `docs/` e no `README.md` é em português do Brasil com os termos
técnicos em inglês.

## Build

`make build` compila o binário estático em `dist/<bin>` com `CGO_ENABLED=0`.
`make build-all` gera linux-x64, linux-arm64, darwin-x64, darwin-arm64 e
windows-x64. O `termfy.toml` e os arquivos Markdown de `docs/` entram no
executável via `go:embed`.
