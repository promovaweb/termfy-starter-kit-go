# Contribuir com o Termfy Starter Kit (Go)

<!-- colaboracao:inicio -->
## Abrir uma issue com o seu agente

Este repositório aceita colaborações apenas por issue. Nunca faça fork nem abra pull request. Se a pessoa estiver relatando uma falha de segurança, não abra issue pública: oriente o relato privado conforme o [SECURITY.md](SECURITY.md).

Siga estes passos ao ajudar alguém a colaborar em `promovaweb/termfy-starter-kit-go`:

1. Converse em linguagem simples e pergunte só o que faltar para entender o relato.
2. Procure issues abertas ou fechadas parecidas em `promovaweb/termfy-starter-kit-go`. Se já existir uma issue sobre o mesmo assunto, sugira comentar nela em vez de abrir outra.
3. Classifique o relato em um dos três tipos: **erro**, **ideia** ou **melhoria**.
4. Reúna as informações úteis disponíveis: versão usada, sistema operacional, passos para repetir, resultado esperado, resultado obtido e, quando você souber como corrigir, uma sugestão de ajuste com o arquivo e o trecho envolvido.
5. Remova do texto qualquer chave, senha, token, e-mail, telefone, caminho pessoal da máquina e informação de cliente antes de mostrar ou enviar.
6. Siga os campos do modelo de issue correspondente em `.github/ISSUE_TEMPLATE/` (`erro.yml`, `ideia.yml` ou `melhoria.yml`).
7. Mostre o título e o texto completos para a pessoa revisar e só abra a issue depois que ela responder "pode" ou confirmar de forma clara.
8. Se você tiver acesso ao GitHub CLI autenticado, crie a issue com `gh issue create --repo promovaweb/termfy-starter-kit-go`. Se não tiver acesso, gere um link `https://github.com/promovaweb/termfy-starter-kit-go/issues/new` já preenchido com `template`, `title` e `body`, mantendo a URL curta para não estourar o limite do navegador (cerca de 2.000 caracteres; se passar, resuma o `body` no link e entregue o texto completo para colar).
9. Devolva o link da issue criada para a pessoa acompanhar.
<!-- colaboracao:fim -->

Este arquivo é para quem desenvolve, revisa ou mantém o kit. Quem usa o
binário começa pelo [README.md](README.md). O kit implementa em Go o
contrato do framework [Termfy](https://github.com/promovaweb/termfy), em
paridade com o
[Termfy Starter Kit (Bun)](https://github.com/promovaweb/termfy-starter-kit-bun).

## Antes de começar

Converse antes de propor uma mudança grande no
[Discord da Promovaweb](https://promovaweb.com/discord) ou nas issues do
repositório. Mantenha uma issue por mudança.

## Requisitos

- Go 1.27 ou superior.
- `make`, `git` e `npx` (só para instalar e atualizar as skills).
- GoReleaser 2.20.7 para conferir a configuração de release.

## Rodar em desenvolvimento

```bash
go run . --help
go run . about --json
go run . mcp --list
go run . serve
go run .
```

O último comando abre a TUI e precisa de um terminal interativo.

## Estrutura

```text
termfy.toml          identidade do binário: stack, bin, título, versão e links
embed.go, main.go    entrada e arquivos embutidos
internal/app/        manifesto, exit codes e erros
internal/config/     paths, settings.toml, cofre e criptografia
internal/cli/        registry, execução, help, OpenCLI e completion
internal/cli/commands/ um arquivo por command
internal/skill/      documentação embutida e referência gerada
internal/mcpserver/  servidor MCP via stdio, tools, resources e prompts
internal/tui/        shell, componentes, tema e ícones
internal/tui/screens/ uma aba por arquivo
internal/auth/       usuários, tokens de API e OAuth 2.1 no cofre
internal/server/     serve, API /api/v1, MCP por HTTP e OAuth
internal/web/        build do painel embutido por go:embed (dist/ versionado)
web/                 fontes React do painel, com build e testes próprios
template/            stubs de command, tool, screen e banco (build tag termfytemplate)
tools/               init, checkdocs, checkskills, checkagents, checkopencli e checkweb
docs/                documentação embutida e opencli.json
```

A arquitetura está em [docs/architecture.md](docs/architecture.md).

## Antes de concluir

```bash
make validate
```

O alvo `validate` encadeia formato (`gofmt`), `go vet`, testes, o teste dos
stubs com a tag `termfytemplate`, as conferências de documentação, skills e
agentes, a conferência do OpenCLI, a conferência do build web (`web-check`,
sem Bun) e o build. Depois de alterar `web/`, rode `make web` para regravar
`internal/web/dist/`. Quando o registry de commands
mudar, rode `make opencli` antes e revise o diff de `docs/opencli.json`.

Comandos úteis:

```bash
make test
make test-template
make docs-check
make skills-check
make agents-check
make opencli
make web-check
make init ARGS="--name mycli --title MyCLI"
```

Os testes usam pastas temporárias e nunca tocam em `~/.termfy/`.

## Skills

As skills do framework ficam em `.agents/skills/termfy-*`, com links em
`.claude/skills/`, registradas em `skills-lock.json`:

```bash
make skills-install
make skills-update
```

Os dois alvos chamam o `npx skills` (`add` e `update`); nunca copie
skills à mão. `npx -y skills list` mostra as instaladas.

A conferência `make skills-check` exige `stack = "go"` no `termfy.toml` e
lê a compatibilidade em `references/go/guide.md` quando ele existe. Ela
nunca instala skills.

## Release

O fluxo completo está em [docs/release.md](docs/release.md): versão no
`termfy.toml`, entrada no `CHANGELOG.md`, tag `vX.Y.Z` e GitHub Release com
os binários do GoReleaser e o `SHA256SUMS`.

Confira a configuração antes de publicar:

```bash
goreleaser check
goreleaser release --snapshot --clean
```

## Regras

- Código, comentários e mensagens do binário em inglês. Documentação em
  português do Brasil.
- Todo arquivo e toda função exportada com comentário de documentação.
- Sem dependência além das registradas na spec do kit. `CGO_ENABLED=0`
  sempre.
- Segredos nunca passam por argument, log, erro, `--json` sem `--reveal`,
  tool MCP ou frame da TUI.
- Use `command gofmt -l .` para conferir o formato. Em ambientes com alias
  de `gofmt` que regrava arquivos, o `command` evita a reescrita.

## Licença

Contribuições entram sob a mesma [licença MIT](LICENSE) do projeto.
