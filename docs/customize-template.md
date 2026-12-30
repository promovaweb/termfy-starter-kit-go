# Personalizar o template

Este repositório é um template do GitHub. Crie o repositório com
**Use this template** e abra o clone no agente. Para fazer o setup, peça:

> Use termfy-init para preparar este projeto com o nome mycli e o título
> My CLI. A ferramenta vai consultar pedidos da loja.

A skill confirma os campos que faltarem, aplica a identidade, confere as
skills e chama `termfy-clispec` para descrever o binário e `termfy-spec`
para a primeira spec. O agente executa os comandos internos, regenera o
OpenCLI e verifica os quatro modos do binário. A publicação fica com
`termfy-release`, quando você solicitar.

O setup troca a identidade do binário em `termfy.toml`, no caminho do módulo
em `go.mod` e em todos os imports, em `README.md`, `AGENTS.md`,
`CLAUDE.md`, `.env.example` e nos workflows. As referências ao framework
continuam com o nome Termfy: as skills `termfy-*`, os repositórios
`promovaweb/termfy*` e as frases que citam o starter kit. O projeto novo
começa na versão `0.1.0`, com um `CHANGELOG.md` próprio, grava
`starter_kit` no `termfy.toml` e não herda a URL do repositório do template
quando ela não é informada.

O comando interno é `go run ./tools/init` (ou `make init ARGS="..."`):

```bash
go run ./tools/init --name mycli --title "My CLI" --module example.com/mycli
go run ./tools/init --name mycli --no-links
```

Sem `--module`, o caminho novo sai de `--repository` ou troca só o último
trecho do módulo atual pelo nome do binário.

O painel web não guarda a identidade do binário. O título, os links e a versão vêm de `/api/v1/about` em tempo de execução. O `init` renomeia só o nome em `web/package.json` e não toca em `internal/web/dist/`. O projeto criado compila com `go build` e abre o painel com o próprio nome, sem refazer o build web. Para trocar o logo, substitua os arquivos de `web/brand/`, ajuste a paleta em `web/styles/tokens.css` e rode `make web`. Para manter o painel, o `go build` basta e dispensa Node e Bun.

Os links da lista `[[links]]` no `termfy.toml` (lista de `label` e `url`,
apenas com `https://`) aparecem no `about`. Eles são herdados na troca de
identidade; passe `--no-links` ao `init` para gravar a lista vazia. Num
projeto criado do template, o `init` também remove do `README.md` os
trechos entre `<!-- template-only:start -->` e `<!-- template-only:end -->`, que
falam só do template (logo, links da Promovaweb, banner e licença), e apaga
`brand/sponsors/`.

Para mudar a identidade depois do setup, use `termfy-brand`.

A pasta `brand/` é a marca do Termfy Starter Kit no GitHub, não do seu binário.
Troque pelo seu logo ou apague a pasta.

## O que mudar depois

| Quer | Onde |
| --- | --- |
| novo command | `template/command/example.go` para `internal/cli/commands/`, registrar em `Root` |
| nova aba | `template/screen/example.go` para `internal/tui/screens/`, registrar em `All` |
| nova tool MCP | `template/tool/example.go` para `internal/mcpserver/`, registrar em `buildToolDefs` |
| banco SQLite | `template/db/` para `internal/db/`, só quando a pessoa pede armazenamento |
| nova key de configuração | schema em `internal/config/settings.go` |
| novo exit code | `internal/app/exitcodes.go` e `internal/app/errors.go` |
| créditos e links | `internal/app/manifest.go` e `termfy.toml` |
| painel web | fontes em `web/`, build com `make web` e `make web-check` na conferência |
| cores da TUI | `internal/tui/theme.go` (slots ANSI e cores padrão) |

Os stubs usam a build tag `termfytemplate` e ficam fora do binário. Ao
copiar um stub para o local definitivo, remova a linha da tag. O teste
`go test -tags termfytemplate ./template/...` compila todos eles.

## Skills

As skills do framework [`promovaweb/termfy`](https://github.com/promovaweb/termfy)
estão instaladas em `.agents/skills/` e registradas em `skills-lock.json`.
Elas ensinam um agente a evoluir o projeto:

| Skill | Uso |
| --- | --- |
| `termfy` | porta de entrada: descrever a ferramenta em uma frase e deixar a skill conduzir o ciclo |
| `termfy-init` | criar o binário a partir do template; o primeiro commit fica com você |
| `termfy-brand` | ajustar nome, título, descrição, autor, links, créditos e paleta |
| `termfy-clispec` | descrever o binário no `CLISPEC.md` e manter a visão macro |
| `termfy-spec` | escrever cada spec de evolução em `specs/` |
| `termfy-api-import` | converter a documentação de uma API em entradas da spec |
| `termfy-api` | client HTTP de serviço externo |
| `termfy-command-set` | família `recurso verbo` com tools e screen |
| `termfy-cli` | commands, options, saída texto/JSON, exit codes e OpenCLI |
| `termfy-tui` | screens, componentes, tema e o visual modern unix |
| `termfy-mcp` | tools, resources, prompts e testes com o Inspector |
| `termfy-web` | páginas, API, escopos e OAuth do modo web |
| `termfy-config` | settings, credenciais, master key e variáveis |
| `termfy-database` | banco SQLite com migrations, só quando a pessoa pede |
| `termfy-test` | testes de CLI, MCP, TUI e config |
| `termfy-review` | auditoria da entrega por gravidade |
| `termfy-docs` | melhorar a documentação embutida e passar no `make docs-check` |
| `termfy-release` | versão, changelog, tag e release |
| `termfy-mcp-client` | configuração nos clientes de agente |

Para atualizar ou reparar as skills, use `termfy-init` no modo de
manutenção. O agente executa os comandos internos e confere a instalação,
os links dos agentes e a compatibilidade. As instruções são alteradas no
framework e distribuídas para os projetos derivados.

### Gerenciar com `npx skills`

As skills do framework são instaladas e gerenciadas com o CLI
[`skills`](https://www.npmjs.com/package/skills), nunca copiando arquivos
à mão. Os alvos do Makefile embrulham estes comandos:

```bash
npx -y skills add https://github.com/promovaweb/termfy -y -a universal -a claude-code -a codex -a antigravity-cli -a opencode -a cursor -a gemini-cli
npx -y skills list
npx -y skills update -y -p
```

O `add` grava `.agents/skills/` e o `skills-lock.json`; o `update` traz a
versão mais nova do framework para os agentes listados. Depois de mexer,
rode `make skills-check` e `make agents-check`. A skill do próprio
binário, em `skills/<bin>-app`, é do projeto e não entra nesse fluxo.
