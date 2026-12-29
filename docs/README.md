# Documentação do {{title}}

`{{bin}}` é um executável único em Go com quatro modos de uso:

| Modo | Como entrar | Para quem |
| --- | --- | --- |
| TUI | `{{bin}}` sem argumentos em um terminal interativo | pessoas |
| CLI | `{{bin}} <command> [options]`, com saída em texto ou `--json` | pessoas, scripts e agentes |
| MCP | `{{bin}} mcp`, servidor Model Context Protocol via stdio | agentes de IA |
| Web | `{{bin}} serve`, painel no navegador, API HTTP e MCP por HTTP | pessoas, scripts e agentes |

Os quatro modos compartilham a mesma identidade (`termfy.toml` e
`internal/app/manifest.go`), a mesma configuração (`~/.{{bin}}/settings.toml`),
o mesmo cofre de credenciais (`~/.{{bin}}/credentials.json`, cifrado) e a mesma
tabela de exit codes.

## Mapa

- [cli.md](cli.md): commands, opções globais, convenções de saída e a referência gerada do registry.
- [web.md](web.md): painel embutido, autenticação, usuários, tokens de API e clientes OAuth.
- [tui.md](tui.md): abas, teclas, paleta, diálogos, mouse, layout, tema e como criar uma screen.
- [configuration.md](configuration.md): settings.toml, credentials.json, master key e variáveis de ambiente.
- [exit-codes.md](exit-codes.md): tabela de exit codes e como tratá-los.
- [architecture.md](architecture.md): pastas, camadas e fluxo de execução.
- [customize-template.md](customize-template.md): usar este repositório como ponto de partida de um novo binário.
- [release.md](release.md): versão, changelog, tag, GitHub Release e binários.
- [opencli.json](opencli.json): descrição OpenCLI gerada por `make opencli`.

O painel web é o app React de `web/`, compilado com Bun em desenvolvimento e embutido no binário em `internal/web/dist/`. Quem usa o template compila com `go build`, sem Node e sem Bun. O `make web-check` acusa um `dist/` desatualizado sem precisar do Bun.

## Documentação embutida

Toda esta pasta entra no binário com `go:embed`. Um agente pode ler tudo sem
acesso ao repositório:

```bash
{{bin}} --skill          # tudo
{{bin}} --skill cli      # só a seção do CLI, com a referência gerada
{{bin}} --skill exit-codes --json
```

Os tópicos aceitos são `cli`, `tui`, `mcp`, `web`, `config`, `exit-codes` e
`reference`. O topic `reference` contém somente a referência gerada do
registry, com commands, options e exit codes.

## Idioma

O código, os nomes de commands, options, keys de configuração, campos do
`--json` e as mensagens do binário são em inglês. Esta documentação é em
português do Brasil, com os termos técnicos preservados em inglês.
