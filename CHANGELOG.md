# Changelog

Formato baseado em Keep a Changelog. Versões seguem SemVer.

## [Unreleased]

## [0.6.4] - 2027-01-01

### Adicionado

- **Integração com o Promovaweb Go SDK (`internal/sdkbridge`)**: ponte para `github.com/promovaweb/go-sdk/{identity,tenant,mcp}` (`PrincipalToActor`, `ContextWithPrincipal` *fail-closed* e `RegisterVaultAccounts`/`LoadVaultAccounts` adaptando o cofre cifrado `config.Vault` para `mcp/accounts.Registry`).
- **Guia para agentes (`COMECE-COM-AGENTE.md`, `README.md` e `agent_guide_test.go`)**: guia operacional na raiz para criar e evoluir projetos Go a partir do template, seção `## Comece com seu agente` no `README.md` (dentro do bloco `template-only`, com blocos completos para criação do binário e para o servidor MCP) e testes automatizados que conferem o tamanho do guia, a URL e os blocos no `README.md` e todos os arquivos/alvos citados no guia. `tools/init` remove `COMECE-COM-AGENTE.md` e `agent_guide_test.go` em projetos derivados.

## [0.6.3] - 2027-01-01

<!-- resumo -->
- Colaboração simplificada por issue no Termfy Starter Kit (Go), com texto pronto para o seu agente de IA abrir erros, ideias ou melhorias.
<!-- /resumo -->

### Alterado

- Adicionada a seção `## Colabore` no `README.md`, o guia para abrir issues com agente no `CONTRIBUTING.md` e os modelos de issue `erro.yml`, `ideia.yml` e `melhoria.yml`, removendo pedidos de pull request.

## [0.6.2] - 2026-12-31

### Alterado

- O README ganha a seção "Apoio", com as empresas que apoiam a Promovaweb:
  StayCloud e Orkesio.

## [0.6.1] - 2026-12-30

### Alterado

- O exemplo de criar um binário para uma API, no README e em
  `docs/api-binary.md`, chama a skill `termfy` e traz o comando de cada
  agente: Claude Code, Codex, Antigravity e Muse Code.
- O guia mostra que o binário também é uma API HTTP: cada tool vira uma
  rota em `/api/v1` e a pessoa pode pedir rotas próprias.

## [0.6.0] - 2026-12-30

### Adicionado

- Criação de API tokens guiada pelo uso no painel: a pessoa escolhe onde
  vai usar a chave (Claude Code, Codex, n8n, script ou CI, ou outro
  cliente), dá o nome e confere o nível de acesso e a validade sugeridos.
  A chave gerada aparece uma única vez, ao lado da configuração pronta do
  cliente e do botão `Test the key`, que faz uma chamada a `/mcp`.
- Fechar a janela sem copiar a chave pede confirmação.

### Corrigido

- Os botões de copiar do painel funcionam também quando o endereço é HTTP
  sem TLS, como o de uma rede local.

## [0.5.1] - 2026-12-29

### Alterado

- A página Docs do painel não repete mais as options, os commands e a
  tabela de exit codes, que têm páginas próprias (CLI e Exit codes).
  `--skill` e `GET /api/v1/docs` continuam com o texto completo.

## [0.5.0] - 2026-12-29

### Adicionado

- Página `/exit-codes` no painel web com a tabela fixa de códigos de
  saída (código, nome e quando acontece), gerada do mesmo documento
  OpenCLI da página `/cli`.

## [0.4.1] - 2026-12-29

### Adicionado

- `docs/customize-template.md` e o `CONTRIBUTING.md` documentam a
  gestão das skills do framework com o `npx skills` (`add`, `list`,
  `update`), que os alvos `skills-install` e `skills-update` chamam.
  A skill do próprio binário (`skills/<bin>-app`) é do projeto e não
  entra nesse fluxo.

## [0.4.0] - 2026-12-29

### Adicionado

- Documentação de recursos na web: página `/cli` com todos os comandos,
  argumentos e opções, gerada de `GET /api/v1/cli` (o documento OpenCLI
  do registry), e a página Tools listando também os resources e prompts
  de `GET /api/v1/mcp`. Comando, parâmetro, tool ou rota nova aparece
  nessas páginas sem editar a web.
- `skills/termfy-app/SKILL.md`: a skill do próprio binário, que ensina
  agentes a operá-lo lendo os parâmetros atuais com `--opencli` e
  `mcp --list`. O `tools/init` renomeia a pasta e o nome para
  `<bin>-app` ao criar o projeto.
- `docs/api-binary.md`: passo a passo para transformar a documentação
  de uma API (ou um `openapi.yaml`) num binário com CLI, MCP e painel,
  a partir de um prompt.
- `CLISPEC.md` retroativo com tudo que o binário já tem (commands,
  telas, MCP, settings e credenciais), gerado do `--opencli` e do
  `mcp --list`, como documentação e exemplo para projetos derivados.
  O `tools/init` o renomeia junto com o binário.

### Alterado

- O build do painel (`make web`) roda só com Go: o `tools/webbuild`
  instala os pacotes de `web/package-lock.json` conferindo o hash de
  cada tarball, compila o CSS com o Tailwind standalone oficial e o
  JavaScript com esbuild. `web/bun.lock` e o build em TypeScript
  saíram; os testes do painel rodam com um shim de `bun:test` sobre o
  `node --test`.

## [0.3.1] - 2026-12-29

### Corrigido

- O print da tela About da TUI (`docs/images/tui-about.png`) saía
  quebrado, com as sequências de link do terminal vazando como texto.
  Print refeito; os demais prints foram recapturados nesta versão.

## [0.3.0] - 2026-12-29

### Adicionado

- Distribuição em container: `Dockerfile` multi-stage com o binário
  estático e o painel embutido, volume de dados em `TERMFY_HOME`,
  `.dockerignore`, alvos `make docker-build`, `docker-up` e
  `docker-down`, e `docs/docker.md`.
- `docker-compose.yml` com o binário e o Cloudflare Tunnel
  (`cloudflared`) na mesma rede, sem porta pública no host: o hostname
  público aponta para o serviço do binário, com o token em variável de
  ambiente.
- Prints de todas as telas da TUI e de todas as páginas do painel em
  `docs/images/`; o README exibe só as telas iniciais.

### Alterado

- Skills do Termfy 0.20.0, que tratam a imagem Docker como artefato da
  release e explicam o modo web atrás do Cloudflare Tunnel.

## [0.2.2] - 2026-12-29

### Adicionado

- Prints da TUI e do painel web na home do README, em `docs/images/`.

### Corrigido

- O ícone do painel (`web/brand/icon.svg`) traz o branding completo, com
  `role="img"`, `aria-label` e `<title>`, igual ao do kit em Bun.

## [0.2.1] - 2026-12-29

### Segurança

- Tools MCP novas saíam sempre marcadas como somente leitura, e um token com o
  escopo `read` poderia chamar uma tool que grava. Cada tool agora declara as
  próprias `annotations`; sem elas, conta como escrita e exige `write`. As
  tools que já vêm no kit só leem e não mudam. Projeto criado da 0.1.x ou da
  0.2.0 com tools que gravam precisa receber esta correção.

### Corrigido

- `make validate` passa logo após o `init`, inclusive com `--no-links` e com
  um binário chamado `notas`.
- O `init` preserva o nome da skill `termfy-web`.
- Testes não dependem mais do número de commands nem da posição das abas.
- Com oito abas em 80 colunas, os nomes no menu não ficam mais grudados.
- `make web-check` aceita `web/node_modules` como link simbólico.

### Alterado

- Skills do Termfy 0.19.0.

## [0.2.0] - 2026-12-29

### Adicionado

- Modo web: `serve` abre o painel no navegador, a API HTTP em `/api/v1` e o
  MCP por Streamable HTTP em `/mcp`, na mesma porta. São as mesmas telas,
  rotas e comandos do kit em Bun.
- Login por usuário e senha, com código de setup no primeiro acesso, tokens de
  API com permissões e validade, e OAuth 2.1 para conectar o ChatGPT e o
  claude.ai.
- Commands `server user`, `server token`, `server oauth`, `server status`,
  `server connect` e `server reset-auth`, e a tool MCP `server_status`.
- Abas Server e Access na TUI, para cuidar de usuários, senhas, tokens e
  conexões com o servidor parado ou no ar.
- API console no painel, para testar as rotas e as tools sem sair do app.
- Settings `server.*`, com o endereço público editável pelo painel, pela TUI e
  pelo `config set`.
- O painel fica em `web/` e o build versionado é embutido no binário. Quem usa
  o template compila só com o Go; `make web` regrava o painel com o Bun e
  `make web-check` acusa um build atrasado.
- `web/tests/browser.mjs` percorre o painel inteiro num navegador, do primeiro
  acesso ao OAuth, em três larguras e nos dois temas.

### Alterado

- Na TUI, uma gravação sempre avisa a tela que a pediu, mesmo se a pessoa
  trocar de aba no meio.
- Os testes nunca usam a pasta de dados de quem os roda.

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
