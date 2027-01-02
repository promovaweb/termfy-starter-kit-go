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
- [mcp.md](mcp.md): servidor MCP via stdio, tools, resources, prompts e configuração nos clientes.
- [web.md](web.md): painel embutido, API HTTP, MCP por HTTP, OAuth 2.1 e administração pelo CLI e pela TUI.
- [tui.md](tui.md): abas (incluindo Server e Access), teclas, paleta, diálogos, mouse, layout, tema e como criar uma screen.
- [configuration.md](configuration.md): settings.toml, credentials.json, master key e variáveis de ambiente.
- [exit-codes.md](exit-codes.md): tabela de exit codes e como tratá-los.
- [architecture.md](architecture.md): pastas, camadas e fluxo de execução.
- [customize-template.md](customize-template.md): usar este repositório como ponto de partida de um novo binário.
- [release.md](release.md): versão, changelog, tag, GitHub Release e binários.
- [docker.md](docker.md): distribuição em container, com o Dockerfile, o volume de dados e o compose com Cloudflare Tunnel.
- [api-binary.md](api-binary.md): como transformar a documentação de uma API (ou um `openapi.yaml`) num binário com CLI, MCP e painel, a partir de um prompt.
- [opencli.json](opencli.json): descrição OpenCLI gerada por `make opencli`.

O painel web é o app React de `web/`, compilado só com Go pelo `tools/webbuild` (esbuild e Tailwind standalone) e embutido no binário em `internal/web/dist/`. Quem usa o template compila com `go build`, sem depender de runtime JavaScript. O `make web-check` acusa um `dist/` desatualizado.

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
