# Termfy Starter Kit (Go)

`termfy`: CLI, TUI, MCP server and web app skeleton in Go, with the Termfy framework skills installed.

## Purpose

Quem cria ferramentas de terminal com agentes precisa de um esqueleto que já
nasça completo: comandos com saída em texto e `--json`, telas no terminal,
tools para outros agentes chamarem e o mesmo binário no navegador. Este
starter kit entrega essa base em Go, com um cofre cifrado para credenciais,
settings tipadas e releases com binários das cinco plataformas. Ele não
implementa nenhum domínio: os commands de exemplo mostram o contrato, e cada
projeto derivado troca o domínio mantendo a estrutura.

Este `CLISPEC.md` foi criado retroativamente em 29/12/2026 para mapear tudo
que o binário já tem, servir de documentação e de exemplo para projetos
derivados. A fonte de verdade continua sendo o registry: `termfy
--opencli`, `termfy mcp --list` e as páginas `/cli`, `/tools` e
`/console` do painel são gerados dele.

## Audiences

| Público | Modo | Necessidade |
| --- | --- | --- |
| pessoa desenvolvedora | CLI texto e `--json` | operar e automatizar o binário com saída estável |
| pessoa desenvolvedora | TUI | ver estado, settings, credenciais e servidor sem sair do terminal |
| agentes (Claude Code, Codex, Antigravity CLI, OpenCode) | MCP | chamar as tools do binário via stdio ou HTTP |
| pessoa desenvolvedora | web | usar o painel, a documentação de recursos e o OAuth com ChatGPT e claude.ai |

## Out of scope

- Qualquer domínio de negócio: o kit é o esqueleto, não uma ferramenta final.
- Banco de dados próprio: o kit guarda settings e credenciais em arquivos locais cifrados.
- Skills de domínio: as 19 skills instaladas são as do framework Termfy.

## Surface

### Commands

| Command | Função | Argumentos e options | Exit codes |
| --- | --- | --- | --- |
| `termfy` | CLI, TUI, MCP and web server skeleton in Go, with the Termfy framework skills installed. | --help, --version, --json, --skill <topic>, --opencli, --no-color | 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 130 |
| `termfy tui` | Open the terminal interface. Requires a TTY. | --tab <tab> | 0, 1, 2, 8, 130 |
| `termfy about` | Show version, executable, runtime, platform and credits. |  | 0, 1, 2 |
| `termfy config` | Read and write preferences in ~/.termfy/settings.toml. |  | 0, 1, 2, 3, 6, 7 |
| `termfy config list` | List every key with its effective value (file merged with defaults). |  | 0, 1, 2, 3, 6, 7 |
| `termfy config get` | Show the value of a key. | <key> | 0, 1, 2, 3, 6, 7 |
| `termfy config set` | Write a value to settings.toml, converting the type according to the schema. | <key> <value> | 0, 1, 2, 3, 6, 7 |
| `termfy config unset` | Remove a key from the file. The key falls back to its default, if any. | <key> | 0, 1, 2, 3, 6, 7 |
| `termfy config path` | Print the data directory and file paths. |  | 0, 1, 2 |
| `termfy config schema` | List the known keys with type, default and description. |  | 0, 1, 2 |
| `termfy credentials` | Store encrypted secrets (AES-256-GCM) in ~/.termfy/credentials.json. |  | 0, 1, 2, 4, 7, 130 |
| `termfy credentials set` | Save or replace a credential. The value is read without echo or from stdin. | <name> · --stdin | 0, 1, 2, 4, 7, 130 |
| `termfy credentials get` | Show a masked credential. Use --reveal for the full value. | <name> · --reveal | 0, 1, 2, 4, 7, 130 |
| `termfy credentials list` | List saved names. Never shows values. |  | 0, 1, 2, 4, 7, 130 |
| `termfy credentials remove` | Remove a credential from the vault. | <name> | 0, 1, 2, 4, 7, 130 |
| `termfy credentials status` | Show file, master key source and number of credentials. |  | 0, 1, 2 |
| `termfy credentials clear` | Delete credentials.json entirely. Keeps master.key. Asks for confirmation on a terminal. | --yes | 0, 1, 2, 4, 7, 130 |
| `termfy credentials rotate-key` | Re-encrypt the existing vault with a new master key and write master.key with mode 0600. | --from-env | 0, 1, 2, 4, 7, 130 |
| `termfy mcp` | Start the MCP server (stdio) with tools, resources and prompts for agents. | --list | 0, 1, 2, 9 |
| `termfy serve` | Start the web mode: web app, HTTP API, MCP over HTTP and OAuth for ChatGPT and claude.ai. | --host <address>, --port <number>, --public-url <url>, --open | 0, 1, 2, 3, 10 |
| `termfy server` | Status, connectivity, users, API tokens and OAuth clients of the web mode. |  | 0, 1, 2 |
| `termfy server status` | Show the configured address, whether the server answers and the authentication counts. |  | 0, 1, 2, 10 |
| `termfy server connect` | Check whether ChatGPT and claude.ai can reach the server over its public URL. |  | 0, 1, 2, 10 |
| `termfy server user` | Manage the users of the web app. |  | 0, 1, 2 |
| `termfy server user set` | Create a web user or change its password. The password is typed without echo, read from stdin or generated. | <username> · --stdin, --generate | 0, 1, 2, 4, 6, 11 |
| `termfy server user list` | List web users with creation and last login dates. |  | 0, 1, 2, 4, 6, 11 |
| `termfy server user remove` | Remove a web user. Its browser sessions stop working at once. | <username> | 0, 1, 2, 4, 6, 11 |
| `termfy server token` | Manage API tokens for /api/v1 and /mcp. |  | 0, 1, 2 |
| `termfy server token create` | Create an API token. The value is shown once; store it in the client that uses it. | <name> · --scope <scopes>, --expires <days> | 0, 1, 2, 4, 6, 11 |
| `termfy server token list` | List API tokens without their values. |  | 0, 1, 2, 4, 6, 11 |
| `termfy server token rotate` | Generate a new value for an API token and invalidate the old one in the same vault write. Keeps name and scopes. | <id> · --expires <days> | 0, 1, 2, 4, 6, 11 |
| `termfy server token revoke` | Revoke an API token by id. | <id> | 0, 1, 2, 4, 6, 11 |
| `termfy server oauth` | Manage OAuth clients connected to /mcp. |  | 0, 1, 2 |
| `termfy server oauth list` | List OAuth clients (ChatGPT, claude.ai and others) and whether they are connected. |  | 0, 1, 2, 4, 6, 11 |
| `termfy server oauth revoke` | Disconnect an OAuth client and revoke its tokens. | <client-id> | 0, 1, 2, 4, 6, 11 |
| `termfy server reset-auth` | Remove every user, API token and OAuth connection. Credentials are kept. | --yes | 0, 1, 2, 4, 6, 11, 130 |
| `termfy skill` | Print the embedded documentation, whole or by topic. Same effect as --skill. | [topic] | 0, 1, 2 |
| `termfy doctor` | Check runtime, terminal, settings, key source and vault readability without changing files. |  | 0, 1, 2, 3 |
| `termfy completion` | Print a registry-generated completion script for bash, zsh or fish. | <shell> | 0, 1, 2 |

### Global options

Toda a árvore aceita as options globais do registry (`--help`, `--version`,
`--json`, `--skill [topic]`, `--opencli` e `--no-color`), descritas em
`docs/cli.md` e na página `/cli` do painel.

### Screens

| Tela | Modo | O que mostra |
| --- | --- | --- |
| Overview | TUI e web | ambiente, estado, contagens e próximos passos |
| Settings | TUI e web | settings tipadas com valores em vigor |
| Credentials | TUI e web | nomes de credenciais com valores mascarados |
| Docs | TUI e web | a documentação embutida (`--skill`) |
| About | TUI | identidade, links e diagnósticos do binário |
| Server | TUI | endereço, estado e URLs do modo web |
| Access | TUI e web | usuários, tokens de API e clientes OAuth |
| CLI | web | todos os commands, argumentos e options, gerados de `/api/v1/cli` |
| Tools | web | tools executáveis e, ao fim, resources e prompts de `/api/v1/mcp` |
| API console | web | as rotas de `/api/v1` para testar com a sessão |
| API tokens | web | tokens de API com escopos e validade, com criação guiada pelo uso |
| Connected apps | web | clientes OAuth conectados |

### MCP

| Tipo | Nome | Descrição |
| --- | --- | --- |
| tool | `about` | Version, executable, runtime, platform and credits of the binary. |
| tool | `exit_codes` | Process exit-code table. |
| tool | `skill` | Embedded documentation, whole or by topic. |
| tool | `config_list` | Every settings.toml key with its effective value. |
| tool | `config_get` | Value of a settings.toml key. |
| tool | `credentials_status` | Saved names and master key source, without values. |
| tool | `doctor` | Diagnose runtime, terminal and configuration health. Returns checks and ok without credential values or file changes. |
| tool | `server_status` | Address, running state and authentication counts of the web mode. |
| resource | `about` | Binary identity and runtime as JSON. |
| resource | `exit-codes` | Exit-code table as JSON. |
| resource | `skill` | Full documentation in Markdown. |
| resource | `skill-topic` | One documentation section. Topics: cli, tui, mcp, web, config, exit-codes, reference. |
| prompt | `operate` | Guides the agent to read the documentation and run a task through the CLI. |

### Settings

As keys tipadas (com tipo, padrão e valores aceitos) estão em
`docs/configuration.md`, geradas do schema, e na página Settings do painel.
O schema é a fonte: `termfy config schema`.

### Credentials

Credenciais vivem no cofre cifrado da pasta de dados (`TERMFY_HOME`),
gravadas com `credentials set` e lidas só pelo nome. Nenhum command, tool
ou página devolve o valor: `docs/configuration.md` traz a convenção de
nomes (`<servico>.<campo>`).

## Specs

As specs 0001 a 0004 são retroativas, registradas a partir das releases (o
detalhamento de cada uma está no `CHANGELOG.md`). Da 0005 em diante, cada
uma tem o próprio arquivo em `specs/`:

| Spec | Entrega | Status |
| --- | --- | --- |
| 0001-base | CLI, TUI e MCP no mesmo executável (0.1.0) | done |
| 0002-web | Modo web com painel, API, OAuth e MCP por HTTP (0.2.0) | done |
| 0003-docker | Distribuição em Docker com Cloudflare Tunnel (0.3.0) | done |
| 0004-recursos-web | Build do painel em Go, páginas de recursos e skill do binário (0.4.0) | done |
| [0005-guided-api-tokens](specs/0005-guided-api-tokens.md) | Criação de API tokens guiada pelo uso no painel (0.6.0) | done |

## Notes

- 2026-12-29: CLISPEC criado retroativamente a partir do `--opencli`, do
  `mcp --list` e das páginas do painel da 0.4.0, para documentar a base e
  servir de exemplo. Evoluções novas entram como specs em `specs/` antes
  do código, pelo ciclo da `termfy-spec`.
- 2026-12-30: spec 0005 entregue na 0.6.0. A criação de API tokens do painel
  parte do lugar onde a chave será usada e termina com a configuração pronta.
