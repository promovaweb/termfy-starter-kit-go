# Termfy Starter Kit

<!-- template-only:start -->

<p align="center">
  <a href="https://promovaweb.com/termfy/">
    <picture>
      <source type="image/svg+xml" srcset="brand/logo/icon.svg">
      <img alt="Termfy Starter Kit" src="brand/logo/icon.png" width="112" height="112">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://promovaweb.com/discord"><img alt="Discord: obter ajuda e conversar com a Comunidade" src="https://img.shields.io/badge/Discord-Obter%20ajuda%20e%20conversar%20com%20a%20Comunidade-5865F2?style=for-the-badge&logo=discord&logoColor=white"></a>
</p>

<p align="center">
  <a href="https://promovaweb.com/termfy/">Portal do Termfy</a> ·
  <a href="https://promovaweb.com/docs/termfy/">Documentação</a> ·
  <a href="https://promovaweb.com/harness/">Harness</a> ·
  <a href="https://promovaweb.com/ferramentas/">Ferramentas</a> ·
  <a href="https://promovaweb.com/discord">Discord</a> ·
  <a href="https://promovaweb.com/planos?utm_source=github&utm_medium=readme&utm_campaign=termfy-starter-kit-go">Planos da Promovaweb</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">Um projeto da <a href="https://promovaweb.com">Promovaweb</a></p>

Esqueleto de binário em [Go](https://go.dev) para construir ferramentas de
terminal com quatro modos no mesmo executável. É o template do GitHub do
framework [Termfy](https://github.com/promovaweb/termfy), e já vem com as
skills do framework instaladas em `.agents/skills/`.

<!-- template-only:end -->

| Modo | Entrada | Para quem |
| --- | --- | --- |
| TUI | `termfy` sem argumentos, em terminal interativo | pessoas |
| CLI | `termfy <command> [options]`, saída em texto ou `--json` | pessoas, scripts e agentes |
| MCP | `termfy mcp`, servidor Model Context Protocol via stdio | agentes de IA |
| Web | `termfy serve`, painel no navegador, API HTTP e MCP por HTTP | pessoas, scripts e agentes |

Os quatro modos compartilham identidade, configuração (`~/.termfy/settings.toml`),
cofre de credenciais cifrado (`~/.termfy/credentials.json`) e a tabela de
exit codes. A TUI usa o [Bubble Tea](https://charm.land); o CLI publica sua
interface no formato [OpenCLI](https://opencli.org); o MCP usa o
[SDK oficial de Go](https://github.com/modelcontextprotocol/go-sdk).

O modo web entrega o painel embutido, a API em `/api/v1`, o MCP por Streamable HTTP em `/mcp` e o OAuth 2.1 para o ChatGPT e o claude.ai. O painel é o app React de `web/`, embutido no binário. Quem usa o template compila com `go build`, sem depender de runtime JavaScript.

A TUI, que abre com `termfy` sem argumentos:

![TUI do Termfy Starter Kit em Go: aba Overview com o menu de abas, o ambiente e o estado](docs/images/tui-overview.png)

O painel web, que abre com `termfy serve`:

![Painel web do Termfy Starter Kit em Go: página Overview com as tools, o endereço MCP e a saúde do binário](docs/images/web-overview.png)

Todo o código é em inglês: arquivos, identificadores, comentários, mensagens,
commands, options, keys e campos do `--json`. A documentação é em português.

<!-- template-only:start -->

## Comece com seu agente

Copie o bloco abaixo, troque o trecho entre colchetes pelo que você quer fazer e envie ao seu agente de código (Claude Code, Codex, Cursor, Antigravity ou Muse):

```text
Quero criar um binário Go de terminal neste projeto usando o Termfy Starter Kit da Promovaweb para Go.

O que eu quero fazer: [ESCREVA AQUI, por exemplo: criar o CLI mycli para consultar pedidos da loja com TUI, saída --json e cofre de credenciais]

Antes de escrever código, leia este arquivo inteiro e siga na ordem:
https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/COMECE-COM-AGENTE.md

Veja como este projeto é organizado, personalize o template com tools/init, diga quais credenciais preciso criar e onde colocá-las, implemente seguindo CLISPEC.md e specs/, teste com o servidor falso e make validate, e me mostre como usar. Não peça minhas chaves na conversa nem grave chaves no código. Pergunte antes de chamar a API de verdade.
```

**Para conectar o seu binário Termfy ao assistente de IA (MCP)**

```text
Quero conectar o meu binário Termfy ao meu assistente de IA usando o servidor MCP embutido do Termfy Starter Kit da Promovaweb para Go.

Antes de escrever código ou configurar o servidor, leia este arquivo inteiro e siga a seção "Servidor MCP e modo Web":
https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/COMECE-COM-AGENTE.md

Configure as credenciais no cofre cifrado, suba o servidor MCP em modo somente leitura por padrão (pergunte antes de habilitar operações destrutivas) e me mostre como conectar no meu assistente. Não peça minhas chaves na conversa nem grave chaves no código.
```

Quer ler o passo a passo completo antes de enviar? Veja [COMECE-COM-AGENTE.md](COMECE-COM-AGENTE.md).

## Sobre o template

Este repositório é um template do GitHub. Clique em **Use this template**,
abra o clone no agente e peça: "Use termfy-init para fazer o setup deste
projeto". Informe o nome do executável e o propósito da ferramenta. O agente
conduz a configuração e as verificações pela skill.

O guia completo está em [docs/customize-template.md](docs/customize-template.md).
Para atualizar ou reparar as skills, use `termfy-init` no modo de
manutenção. O guia do método e o ebook ficam no
[framework](https://github.com/promovaweb/termfy).

<!-- template-only:end -->

## Requisitos

Go 1.27 ou superior para compilar a partir do código, inclusive para reconstruir o painel web com `make web`. Os binários das
releases não precisam de runtime: são executáveis únicos, sem CGO.

## Instalação

Baixe o binário da sua plataforma na página de releases, confira o
`SHA256SUMS` e coloque o arquivo no `PATH`:

```bash
sha256sum -c SHA256SUMS
install -m 0755 termfy-linux-x64 ~/.local/bin/termfy
termfy --version
```

Os nomes seguem o padrão `termfy-<sistema>-<arquitetura>`: `linux` e
`darwin` em `x64` e `arm64`, e `windows` em `x64`.

Ou rode em container, com o painel web e os dados num volume:

```bash
make docker-build
docker run -d --name termfy -p 127.0.0.1:8080:8080 -v termfy-data:/data termfy:local
```

Para publicar o painel com Cloudflare Tunnel, o `docker-compose.yml` da
raiz sobe o binário e o `cloudflared` na mesma rede. O passo a passo
inteiro está em [docs/docker.md](docs/docker.md).

## Primeiros passos

```bash
termfy about
termfy credentials set openai.api_key
termfy config list
termfy doctor
termfy
```

Sem argumentos em um terminal interativo, o binário abre a TUI com as abas
Overview, Settings, Credentials, Docs, About, Server e Access.

<!-- template-only:start -->
<!-- apoio:inicio -->
<!-- markdownlint-capture -->
<!-- markdownlint-disable MD013 MD033 -->

## Apoio

Este projeto é aberto e gratuito. Obrigado às empresas que apoiam o trabalho da Promovaweb e ajudam a manter este repositório.

<table>
  <tr>
    <td width="50%" align="center" valign="top">
      <a href="https://cart.staycloud.com/aff?aff=343&amp;to=vps-cloud&amp;utm_source=afiliado&amp;utm_campaign=promovaweb&amp;utm_medium=readme&amp;utm_content=termfy-starter-kit-go" rel="sponsored noopener"><img src="https://media.promovaweb.com/apoiadores/staycloud.png" alt="StayCloud: feche o notebook, seus agentes continuam no servidor. VPS em São Paulo, com acesso root e NVMe."></a><br><br>
      <a href="https://cart.staycloud.com/aff?aff=343&amp;to=vps-cloud&amp;utm_source=afiliado&amp;utm_campaign=promovaweb&amp;utm_medium=readme&amp;utm_content=termfy-starter-kit-go" rel="sponsored noopener"><strong>StayCloud</strong></a><br>
      VPS no Brasil para aplicações e agentes de código.<br>
      <sub>Link de afiliado: a Promovaweb recebe comissão pelas contratações.</sub>
    </td>
    <td width="50%" align="center" valign="top">
      <a href="https://orkesio.com/?utm_source=github&amp;utm_medium=readme&amp;utm_campaign=promovaweb&amp;utm_content=termfy-starter-kit-go"><img src="https://media.promovaweb.com/apoiadores/orkesio.png" alt="Orkesio: uma chamada de API, mensagem entregue no WhatsApp. API de WhatsApp com suporte humano."></a><br><br>
      <a href="https://orkesio.com/?utm_source=github&amp;utm_medium=readme&amp;utm_campaign=promovaweb&amp;utm_content=termfy-starter-kit-go"><strong>Orkesio</strong></a><br>
      API para integrar o seu sistema ao WhatsApp.
    </td>
  </tr>
</table>

<!-- markdownlint-restore -->
<!-- apoio:fim -->
<!-- template-only:end -->

## Criar um binário para uma API

Você cola a documentação de um sistema (ou o `openapi.yaml` dele) num
prompt e o agente monta o resto: lê a documentação, mostra a proposta de
commands por recurso, grava o `CLISPEC.md` e as specs, implementa o
client HTTP com a credencial no cofre e cria os commands de CLI com as
tools MCP e as rotas da API HTTP. Um prompt basta, chamando a skill
`termfy`, que coordena as outras. Abra o projeto criado pelo template e
rode o exemplo do seu agente:

### Claude Code

```bash
claude '/termfy Crie um binário chamado loja a partir do openapi.yaml em docs/api/.
Quero consultar pedidos e clientes pela CLI, pelo MCP e pela API HTTP do
binário, com o token guardado no cofre. Comece pelos recursos de leitura.'
```

### Codex

```bash
codex '$termfy Crie um binário chamado loja a partir do openapi.yaml em docs/api/.
Quero consultar pedidos e clientes pela CLI, pelo MCP e pela API HTTP do
binário, com o token guardado no cofre. Comece pelos recursos de leitura.'
```

### Antigravity

```bash
agy -i '/termfy Crie um binário chamado loja a partir do openapi.yaml em docs/api/.
Quero consultar pedidos e clientes pela CLI, pelo MCP e pela API HTTP do
binário, com o token guardado no cofre. Comece pelos recursos de leitura.'
```

### Muse Code

```bash
muse 'Use a skill termfy. Crie um binário chamado loja a partir do openapi.yaml em docs/api/.
Quero consultar pedidos e clientes pela CLI, pelo MCP e pela API HTTP do
binário, com o token guardado no cofre. Comece pelos recursos de leitura.'
```

### A sua própria API

O binário que você cria também é uma API. Com `loja serve`, cada tool vira
uma rota em `/api/v1`, protegida pelos API tokens do painel, e você pode
pedir rotas suas:

| Você quer | Como fica |
| --- | --- |
| chamar uma tool por HTTP | `POST /api/v1/tools/orders_list`, criada junto com a tool |
| uma rota sua, com outro formato ou juntando dados | peça ao agente, por exemplo `GET /api/v1/orders/late` |
| importar a API em outro sistema | `GET /api/v1/openapi.json`, com as tools e as rotas próprias |

Os recursos novos aparecem sozinhos na documentação do painel web: os
commands em `/cli`, as tools, resources e prompts em `/tools`, as rotas
em `/console` e os códigos de saída em `/exit-codes`. O passo a passo
completo, com o que aprovar em cada etapa, está em
[docs/api-binary.md](docs/api-binary.md).

## Commands

| Command | Função |
| --- | --- |
| `termfy` | abre a TUI com as abas Overview, Settings, Credentials, Docs, About, Server e Access |
| `termfy tui [--tab overview\|settings\|credentials\|docs\|about\|server\|access]` | abre a TUI em uma aba |
| `termfy about` | versão, executável, runtime, plataforma, links e créditos |
| `termfy config list\|get\|set\|unset\|path\|schema` | preferências em `settings.toml` |
| `termfy credentials set\|get\|list\|remove\|status\|clear\|rotate-key` | segredos cifrados em `credentials.json` |
| `termfy mcp [--list]` | servidor MCP via stdio |
| `termfy serve` | painel web, API HTTP, MCP por HTTP e OAuth 2.1 |
| `termfy server user\|token\|oauth\|status\|connect\|reset-auth` | usuários, tokens, clientes OAuth, diagnóstico e limpeza de autenticação |
| `termfy doctor` | diagnóstico de runtime, terminal e configuração |
| `termfy completion bash\|zsh\|fish` | scripts de completion |
| `termfy skill [topic]` | documentação embutida |

Options globais: `--help`, `--version`, `--json`, `--skill [topic]`,
`--opencli`, `--no-color`. Referência completa em [docs/cli.md](docs/cli.md).

## Documentação embutida

```bash
termfy --skill            # tudo, em Markdown
termfy --skill mcp        # uma seção: cli, tui, mcp, web, config, exit-codes, reference
termfy --opencli          # descrição OpenCLI em JSON
```

A pasta [docs/](docs/README.md) entra no binário com `go:embed`. Um agente
lê a documentação sem acesso ao repositório.

## Saída para scripts

Com `--json`, toda saída usa o envelope `{ ok, command, data }` ou
`{ ok, command, error }`, inclusive nos erros.

| Code | Name |
| --- | --- |
| 0 | `SUCCESS` |
| 1 | `GENERIC_ERROR` |
| 2 | `USAGE` |
| 3 | `CONFIG` |
| 4 | `CREDENTIALS` |
| 5 | `NETWORK_OR_API` |
| 6 | `NOT_FOUND` |
| 7 | `PERMISSION` |
| 8 | `NO_TTY` |
| 9 | `MCP` |
| 10 | `SERVER` |
| 11 | `AUTH` |
| 130 | `INTERRUPTED` |

Detalhes em [docs/exit-codes.md](docs/exit-codes.md).

## Configuração e credenciais

```bash
termfy config get tui.theme
termfy credentials set openai.api_key
printf '%s' "$TOKEN" | termfy credentials set github.token --stdin
termfy credentials status
```

Os arquivos ficam em `~/.termfy/` com permissão 0600. As credenciais são
cifradas com AES-256-GCM; a master key vem de `TERMFY_MASTER_KEY` ou de
`~/.termfy/master.key`. Veja [docs/configuration.md](docs/configuration.md).

## MCP

```json
{ "mcpServers": { "termfy": { "command": "termfy", "args": ["mcp"] } } }
```

Tools: `about`, `exit_codes`, `skill`, `config_list`, `config_get`,
`credentials_status`, `doctor`, `server_status`. Resources: `termfy://about`,
`termfy://exit-codes`, `termfy://skill`, `termfy://skill/{topic}`. Prompt:
`operate`. Nenhuma tool devolve o valor de uma credencial.
Configuração nos clientes em [docs/mcp.md](docs/mcp.md).

## Links

A lista `[[links]]` do `termfy.toml` (cada item com `label` e `url`, só
`https`) aparece no `about` em texto, em `--json` e na tool MCP, e na aba
About da TUI. O `init` herda a lista; `--no-links` grava a lista vazia.

## Documentação

- [docs/cli.md](docs/cli.md): commands e opções.
- [docs/tui.md](docs/tui.md): abas, teclas, tema e telas.
- [docs/mcp.md](docs/mcp.md): tools, resources e prompts.
- [docs/web.md](docs/web.md): modo web, painel, API HTTP, MCP por HTTP e OAuth 2.1.
- [docs/configuration.md](docs/configuration.md): settings, cofre e variáveis.
- [docs/customize-template.md](docs/customize-template.md): criar um binário.
- [docs/release.md](docs/release.md): versão, tag e GitHub Release.
- Manual do framework: <https://promovaweb.com/docs/termfy/>

## Feito com

| Projeto | Uso |
| --- | --- |
| [Termfy](https://github.com/promovaweb/termfy) | framework de CLI, TUI, MCP e web da Promovaweb |
| [Go](https://go.dev) | linguagem, compilador e biblioteca padrão |
| [Cobra](https://cobra.dev) | árvore de comandos |
| [Bubble Tea](https://charm.land) | interface de terminal |
| [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) | servidor MCP via stdio e HTTP |
| [BurntSushi TOML](https://github.com/BurntSushi/toml) | leitura e escrita de TOML |
| [modernc.org/sqlite](https://modernc.org/sqlite) | SQLite em Go puro, só nos stubs de banco |

<!-- template-only:start -->
<!-- colaboracao:inicio -->
## Colabore

Não recebemos pull requests neste repositório. Se você encontrou um erro, teve uma ideia ou quer propor uma melhoria, copie a frase abaixo e cole no seu agente de IA para abrir uma issue:

```text
Leia https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/CONTRIBUTING.md e abra para mim uma issue no repositório promovaweb/termfy-starter-kit-go. O que eu quero contar: <escreva aqui o erro, a ideia ou a melhoria, do seu jeito>
```

Prefere escrever direto pelo navegador? [Abra uma issue no GitHub](https://github.com/promovaweb/termfy-starter-kit-go/issues/new/choose).
<!-- colaboracao:fim -->
<!-- template-only:end -->

## Contribuir

O desenvolvimento, os testes e o fluxo de release estão no
[CONTRIBUTING.md](CONTRIBUTING.md).

<!-- template-only:start -->

## Comunidade e suporte

- **Discord:** [obter ajuda e conversar com a Comunidade](https://promovaweb.com/discord).
- **Bugs e pedidos:** abra uma [issue](https://github.com/promovaweb/termfy-starter-kit-go/issues)
  com a versão, o sistema operacional e o passo a passo para reproduzir.
- **Novidades:** acompanhe o [CHANGELOG](CHANGELOG.md) e as
  [releases](https://github.com/promovaweb/termfy-starter-kit-go/releases).

## Promovaweb

O Termfy Starter Kit é mantido pela [Promovaweb](https://promovaweb.com),
comunidade de co-working digital onde profissionais aprendem a construir,
automatizar e gerir negócios de tecnologia e IA com aulas ao vivo, Co-works
e revisão de projetos reais.

Quer usar o Termfy Starter Kit em projetos de verdade, com acompanhamento?
Conheça os
[planos da Promovaweb](https://promovaweb.com/planos?utm_source=github&utm_medium=readme&utm_campaign=termfy-starter-kit-go).

## Licença

Distribuído sob a [licença MIT](LICENSE), porque o starter kit é a base do
binário de quem usa: a ferramenta que você cria a partir dele é sua e pode
ter a licença que você escolher. O framework
[Termfy](https://github.com/promovaweb/termfy), com as skills e o método,
segue sob a GNU AGPL 3.0. A licença não concede o uso do nome e do logo do
Termfy nem da marca Promovaweb.

<!-- template-only:end -->
