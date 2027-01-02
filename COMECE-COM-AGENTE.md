# Comece com seu agente: Termfy Starter Kit (Go)

Este guia é para o agente trabalhando no **novo projeto da pessoa** criado a partir deste modelo. Para desenvolver ou manter o próprio template, leia o [AGENTS.md](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/AGENTS.md).

## 1. O que é

O `github.com/promovaweb/termfy-starter-kit-go` é o template do GitHub em Go do framework [Termfy](https://github.com/promovaweb/termfy) para criar um binário único de terminal com quatro modos integrados no mesmo executável:

- **TUI (`<bin>` sem argumentos):** interface interativa no terminal com Bubble Tea, paleta ANSI do terminal e navegação por `Tab`/`Shift+Tab`.
- **CLI (`<bin> <command> [options]`):** comandos com saída em texto ou `--json`, esquema `--opencli` e tabela semântica de exit codes.
- **MCP (`<bin> mcp`):** servidor Model Context Protocol via `stdio` para agentes de IA.
- **Web (`<bin> serve`):** painel React embutido no binário, API HTTP em `/api/v1`, MCP por Streamable HTTP em `/mcp` e OAuth 2.1.

Os quatro modos compartilham identidade (`termfy.toml`), preferências em TOML (`~/.<bin>/settings.toml`), cofre cifrado de credenciais (`~/.<bin>/credentials.json`), documentação embutida (`--skill`) e as skills `termfy-*` já instaladas em `.agents/skills/` e `.claude/skills/`.

**Quando não usar:**

- O projeto não é uma ferramenta de linha de comando / terminal em Go.
- A pessoa só quer uma biblioteca Go para importar em outro sistema, sem executável próprio.
- A pessoa só quer um script descartável sem CLI, TUI, cofre de credenciais nem servidor MCP.

## 2. Olhe o projeto antes

Antes de personalizar ou escrever código, confira o ambiente e o repositório criado a partir do template nesta ordem:

1. Verifique que está na pasta do repositório criado via **Use this template** (não dentro do repositório do template original).
2. Confira a versão do Go instalada com `go version`: o starter kit exige **Go 1.27 ou superior** (`go.mod`).
3. Leia `termfy.toml` e `go.mod` para saber se o projeto ainda tem a identidade padrão (`termfy`) ou se já foi personalizado com `tools/init`.
4. Confira se `CLISPEC.md` e `specs/` já descrevem o produto da pessoa ou se ainda trazem o conteúdo do template.
5. Confirme com a pessoa o nome curto do executável (`--name`), o título (`--title`), o módulo Go (`--module`) e o propósito principal antes de rodar `tools/init`.

## 3. Instale e personalize o template

Crie o repositório no GitHub clicando em **Use this template**, clone o repositório novo e rode o personalizador interno (ou siga a skill `termfy-init`):

```bash
go run ./tools/init --name mycli --title "My CLI" --module example.com/mycli
```

Para não herdar os links padrão da Promovaweb no `termfy.toml`, acrescente `--no-links`:

```bash
go run ./tools/init --name mycli --title "My CLI" --module example.com/mycli --no-links
```

O `tools/init` atualiza:

- `termfy.toml` (identidade do binário, versão inicial `0.1.0` e origem `starter_kit`);
- `go.mod` e todos os imports Go para o módulo escolhido;
- `README.md` (removendo os trechos entre `<!-- template-only:start -->` e `<!-- template-only:end -->`), `AGENTS.md`, `CLAUDE.md`, `.env.example` e workflows;
- `skills/termfy-app/SKILL.md` (renomeada para `skills/<bin>-app/SKILL.md`) e `web/package.json` compilando tudo com `go build`.

Em seguida, gere o contrato OpenCLI atualizado e valide os quatro modos:

```bash
make opencli
make validate
```

## 4. Credenciais e configuração

O binário guarda preferências em TOML e segredos no cofre cifrado, nunca em texto puro dentro de `settings.toml`:

- Preferências: `~/.<bin>/settings.toml` (migrado automaticamente se existir um `settings.json` legado).
- Cofre cifrado: `~/.<bin>/credentials.json`.
- Chave mestra: `~/.<bin>/master.key` (gerada automaticamente quando a variável de ambiente não é definida).

Variáveis de ambiente suportadas (veja `.env.example` na raiz):

- `TERMFY_MASTER_KEY` (opcional, renomeada pelo `init` para `<BIN>_MASTER_KEY`): chave hexadecimal de 32 bytes (`openssl rand -hex 32`) para cifrar `credentials.json`.
- `TERMFY_HOME` (opcional, renomeada para `<BIN>_HOME`): diretório alternativo para `settings.toml` e `credentials.json`.
- `NO_COLOR=1` (opcional): desativa cores na saída de texto.

Regras de segurança:

- Nunca peça chaves reais na conversa, nunca grave segredos no código ou em testes e nunca passe credenciais como argumento posicional de CLI.
- Leia segredos exclusivamente pelas funções do cofre em `internal/config` (`credentials.go`) e nunca os imprima em logs, erros, `--json` (sem `--reveal`), tools MCP ou frames da TUI.
- Mantenha `.env` no `.gitignore` e registre apenas nomes vazios em `.env.example`.

## 5. Encaixe no sistema e ciclo de evolução

Siga sempre o ciclo de especificação do framework usando as skills já instaladas em `.agents/skills/` (ou `.claude/skills/`):

1. Escreva a visão macro do binário em `CLISPEC.md` usando a skill `termfy-clispec`.
2. Antes de implementar qualquer command, screen ou tool nova, crie a spec de evolução em `specs/NNNN-slug.md` usando `termfy-spec`.
3. Mantenha um arquivo por command, por screen e por grupo de tools, ligando-os nos registros centrais:
   - Commands CLI: `internal/cli/commands/root.go` (stubs em `template/command/example.go`).
   - Telas TUI: `internal/tui/screens/registry.go` (stubs em `template/screen/example.go`).
   - Tools MCP: `internal/mcpserver/` em `buildToolDefs` (stubs em `template/tool/example.go`).
   - Banco SQLite (somente se a pessoa pedir armazenamento): `template/db/` para `internal/db/`.
   - Chaves de configuração TOML: `internal/config/settings.go`.
4. Ao copiar qualquer stub de `template/`, remova a linha `//go:build termfytemplate` no topo do arquivo.
5. Documente toda nova option, argument, subcommand, tool e key em `docs/` e no registry para manter `--skill` e `--opencli` sincronizados.

## 6. Receitas mais comuns

### Rodar os quatro modos localmente

```bash
go run . about
go run . config list --json
go run . doctor
go run .
```

### Compilar o binário estático (sem CGO)

```bash
make build
./dist/<bin> --version
```

### Atualizar o painel web após alterar `web/`

O painel compilado já vem embutido em `internal/web/dist/`; só rode `make web` quando editar arquivos em `web/` (logo em `web/brand/` ou tokens em `web/styles/tokens.css`):

```bash
make web
make web-check
```

### Subir em container com volume persistente

```bash
make docker-build
docker run -d --name <bin> -p 127.0.0.1:8080:8080 -v <bin>-data:/data <bin>:local
```

## 7. Erros e exit codes

Não invente números de saída nos commands: reutilize os códigos semânticos de `internal/app/exitcodes.go`:

- `0` (`ExitSuccess`): operação concluída.
- `1` (`ExitGenericError`): falha inesperada sem classificação específica.
- `2` (`ExitUsage`): argumentos, options ou subcommand inválidos.
- `3` (`ExitConfig`): `settings.toml` ausente, inválido ou com chave desconhecida.
- `4` (`ExitCredentials`): `credentials.json` ilegível, chave mestra ausente ou credencial não encontrada.
- `5` (`ExitNetworkOrAPI`): falha de rede ou resposta inesperada da API externa.
- `6` (`ExitNotFound`): recurso solicitado não existe.
- `7` (`ExitPermission`): permissão negada no sistema de arquivos.
- `8` (`ExitNoTTY`): TUI chamada sem terminal interativo (`stdin`/`stdout` não é TTY).
- `9` (`ExitMCP`): servidor MCP falhou ao iniciar ou perdeu o transporte `stdio`.
- `10` (`ExitServer`): servidor web falhou ao iniciar (porta em uso, host ou URL pública inválidos).
- `11` (`ExitAuth`): falha de autenticação/autorização ou servidor ainda sem primeiro usuário.
- `130` (`ExitInterrupted`): entrada cancelada ou processo interrompido.

Regras operacionais de saída e repetição:

- `stdout` recebe apenas dados (e frames JSON-RPC no modo `mcp`); `stderr` recebe progresso e avisos.
- Nunca repita automaticamente chamadas de escrita, criação ou exclusão em APIs externas quando houver falha de rede ou resposta ambígua.

## 8. Testes

O starter kit já inclui checagens automatizadas de código, stubs de template, documentação embutida, skills, instruções de agentes, OpenCLI e assets web.

```bash
make test
make test-template
make validate
```

Ao escrever novos commands, tools MCP ou clients HTTP:

- Use `net/http/httptest` (servidor falso local) para qualquer chamada HTTP; nunca chame APIs reais em testes.
- Em telas da TUI, teste a navegação por `Tab` e `Shift+Tab` nos dois sentidos, ativação por `Enter`, foco preso em diálogos e retorno do foco ao fechar.
- Em tools MCP e commands CLI, teste tanto saída texto quanto `--json` e os exit codes de erro de `internal/app/exitcodes.go`.

## 9. Servidor MCP e modo Web

O próprio binário já expõe o servidor MCP em dois transportes:

- **STDIO local:** `<bin> mcp` (liste tools disponíveis com `<bin> mcp --list`).
- **Streamable HTTP com OAuth 2.1:** `<bin> serve` (expõe o painel web, `/api/v1` e `/mcp`).

Boas práticas ao adicionar tools MCP (`termfy-mcp` e `termfy-mcp-client`):

- Mantenha a skill do binário (`skills/<bin>-app/SKILL.md`) alinhada para que agentes descubram parâmetros via `--opencli` e `mcp --list`.
- Nunca exponha segredos do cofre em retornos de tools MCP nem misture logs no `stdout` do transporte `stdio`.
- Pergunte à pessoa antes de habilitar ou expor operações destrutivas em clientes de agente.

## 10. Confira antes de entregar

- `termfy.toml`, `go.mod`, imports, `README.md`, `AGENTS.md` e `skills/<bin>-app/SKILL.md` refletem o nome do novo projeto.
- Toda configuração própria usa sintaxe TOML com extensão `.toml` e nenhum segredo foi gravado no código ou impresso em log.
- `CLISPEC.md` e as specs em `specs/` estão atualizados e marcados.
- `make validate` passou sem erros (`fmt`, `vet`, `test`, `test-template`, `docs-check`, `skills-check`, `agents-check`, `opencli-check`, `web-check` e `build`).

## 11. Onde achar o resto

- [README do starter kit](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/README.md)
- [Personalizar o template](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/customize-template.md)
- [Arquitetura](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/architecture.md)
- [CLI e OpenCLI](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/cli.md)
- [TUI](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/tui.md)
- [Servidor MCP](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/mcp.md)
- [Modo Web e OAuth 2.1](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/web.md)
- [Configuração e cofre de credenciais](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/configuration.md)
- [Exit codes](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/exit-codes.md)
- [Docker e Cloudflare Tunnel](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/docker.md)
- [Release](https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/docs/release.md)
- [Framework Termfy](https://github.com/promovaweb/termfy)
