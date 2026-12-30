# Modo web

`{{bin}} serve` sobe o quarto modo do binário: um servidor HTTP que entrega, no mesmo processo e na mesma porta:

- a API HTTP em `/api/v1`, com descrição OpenAPI 3.1 em `/api/v1/openapi.json`;
- o servidor MCP por Streamable HTTP sem sessão em `/mcp`;
- o servidor OAuth 2.1 para conectar o ChatGPT, o claude.ai e outros clientes MCP com login e consentimento;
- o painel web embutido, com as telas de visão geral, tools, console da API, tokens, apps conectados, settings, credenciais e docs.

Nada disso exige banco de dados. Usuários, tokens de API, clientes OAuth e concessões ficam no mesmo cofre cifrado das credenciais (`~/.{{bin}}/credentials.json`), em entradas reservadas com o prefixo `@auth/` que `credentials list` não mostra.

| Entrada | Conteúdo |
| --- | --- |
| `@auth/users` | usuários com hash de senha em argon2id |
| `@auth/tokens` | tokens de API com hash SHA-256 |
| `@auth/oauth-clients` | clientes OAuth registrados ou vistos por documento |
| `@auth/oauth-grants` | concessões com hashes de access e refresh tokens |
| `@auth/keys` | chave de assinatura das sessões |

O formato é o mesmo do kit em Bun. Um usuário ou token criado em um kit funciona no outro.

## Painel embutido

O painel é o mesmo app React do kit em Bun. As fontes ficam em `web/`, com `package.json` e `package-lock.json` próprios. Os tipos da API ficam em `web/lib/api-types.ts`. O título, os links, a versão do rodapé e o nome ao lado do logo vêm de `/api/v1/about`, que lê o `termfy.toml`. O `dist/` embutido não guarda a identidade do binário.

O build de desenvolvimento roda só com Go e grava em `internal/web/dist/`, sem source map:

```bash
make web
```

O resultado é versionado e entra no binário por `go:embed` em `internal/web/embed.go`. Quem cria um projeto a partir do template compila com `go build`, sem Node e sem Bun. O `init` só renomeia o `web/package.json`. Ele não toca no `dist/`, e o projeto criado abre o painel com o próprio nome sem refazer o build.

O `tools/webbuild` instala os pacotes do `package-lock.json` conferindo o hash de cada tarball, compila o CSS com o binário standalone oficial do Tailwind e o JavaScript com esbuild, tudo em Go: nem Bun nem Node entram no build. O build grava um hash das fontes de `web/` no `index.html` gerado. A conferência compara esse hash com as fontes atuais:

```bash
make web-check
```

Ela acusa um `dist/` desatualizado e roda no `make validate` e no CI. Depois de alterar qualquer arquivo de `web/`, rode `make web` e versione o `dist/` novo.

Para trocar o logo, substitua os arquivos de `web/brand/` e rode `make web`. A paleta fica em `web/styles/tokens.css`. Os testes da lógica do console, do router e da página Docs rodam com `go run ./tools/webbuild test` (esbuild com um shim de `bun:test` sobre o `node --test`). O roteiro de navegador fica em `web/tests/browser.mjs`, fora do `make validate`, e está descrito no fim desta página.

## Subir o servidor

```bash
{{bin}} serve
{{bin}} serve --port 4321 --open
{{bin}} serve --host 0.0.0.0 --public-url https://tools.exemplo.com
```

A porta padrão sai de um hash do nome do binário na faixa de 40000 a 49999, para que dois binários derivados não disputem a mesma porta. As options valem para a execução; os valores fixos ficam nas keys `server.*` de `settings.toml`.

| Option | Efeito |
| --- | --- |
| `--host <address>` | Endereço de escuta. `0.0.0.0` aceita outras máquinas. |
| `--port <number>` | Porta TCP. `0` escolhe uma porta livre. |
| `--public-url <url>` | URL pública usada no OAuth e nos links. Tem prioridade sobre `settings.toml`. |
| `--open` | Abre o endereço no navegador padrão. |

O servidor escreve o endereço, o log de acesso (método, caminho, status e tempo, sem query string, cookie ou token) e os avisos em stderr. `SIGINT` e `SIGTERM` encerram o servidor de forma limpa. Porta ocupada ou endereço inválido saem com exit code 10 (`SERVER`).

Sem `--public-url`, alterar `server.public_url` em `settings.toml` ou via `PUT /api/v1/config` atualiza o endereço público sem reiniciar o servidor.

## Primeiro acesso e usuários

Enquanto não existe usuário, `serve` imprime em stderr um código de setup de dez caracteres, válido uma vez e só naquele processo. Ele pode ser usado em `POST /api/v1/setup` para criar o primeiro usuário.

Pelo terminal:

```bash
{{bin}} server user set admin
{{bin}} server user set admin --generate
printf '%s' "$SENHA" | {{bin}} server user set admin --stdin
{{bin}} server user list
{{bin}} server user remove alice
```

A senha nunca passa por argumento. Ela é digitada sem eco, lida da primeira linha do stdin ou gerada com 24 caracteres sem ambiguidade. A senha precisa de dez caracteres ou mais e fica gravada com argon2id. A sessão do navegador dura 12 horas em cookie `HttpOnly` assinado. Trocar a senha encerra as sessões abertas daquele usuário. Remover o usuário encerra também as conexões OAuth que ele autorizou.

## Conectar o ChatGPT e o claude.ai

Esses clientes exigem HTTPS. Prefira expor na porta 443.

1. Exponha o servidor local com HTTPS na porta 443 (por exemplo, `tailscale funnel --bg --https=443 http://127.0.0.1:<porta>`).
2. Configure o endereço público e o cabeçalho de proxy:

```bash
{{bin}} config set server.public_url https://<sua-maquina>.ts.net
{{bin}} config set server.trust_proxy true
```

3. Suba o servidor com `{{bin}} serve` e rode o diagnóstico de conexão:

```bash
{{bin}} server connect
```

4. Com tudo verde, cadastre `https://<sua-maquina>.ts.net/mcp` no conector MCP do cliente.

### Diagnóstico de 401 no log do servidor

Quando `/mcp` ou `/api/v1` recusa um token ou recebe uma chamada sem credencial, a linha de acesso do 401 em stderr inclui `auth=<motivo>`, sem nunca registrar token, prefixo, cookie ou query string.

| Motivo no log | Causa | Como resolver |
| --- | --- | --- |
| `missing` | Requisição sem header `Authorization` ou sem cookie de sessão em `/api/v1`. | Envie `Authorization: Bearer <token>`, faça login ou conclua o fluxo OAuth. |
| `malformed` | Header `Authorization` fora do formato `Bearer <token>`. | Corrija o header para `Authorization: Bearer <token>`. |
| `unknown` | Token inexistente, revogado ou rotacionado. | Crie ou rotacione o token e atualize o cliente. |
| `expired` | Token de API ou access token OAuth venceu. | Rotacione o token de API ou reconecte o cliente OAuth. |
| `wrong_resource` | Access token OAuth emitido para outra URL de `/mcp`. | Confirme `server.public_url`, rode `{{bin}} server connect` e reconecte o cliente. |

### Como o OAuth funciona

| Peça | Padrão |
| --- | --- |
| Descoberta | `/.well-known/oauth-protected-resource/mcp` (RFC 9728) e `/.well-known/oauth-authorization-server` (RFC 8414, com alias OpenID) |
| Registro do cliente | registro dinâmico em `/oauth/register` (RFC 7591) ou documento de metadados do cliente (`client_id` em HTTPS) |
| Autorização | `/oauth/authorize` com PKCE S256 obrigatório e `resource` igual à URL de `/mcp` (RFC 8707) |
| Tokens | `/oauth/token`: access token de 1 hora e refresh token rotativo de 30 dias |
| Revogação | `/oauth/revoke` |

Todo cliente é público. O código de autorização vale 60 segundos e uma vez. Um refresh token já usado que volte revoga a conexão inteira. O OAuth concede `read` e `write`, nunca `admin`.

## Escopos e tokens de API

```bash
{{bin}} server token create n8n
{{bin}} server token create ci --scope read --expires 90
{{bin}} server token list
{{bin}} server token rotate tok_0123456789
{{bin}} server token rotate tok_0123456789 --expires 90
{{bin}} server token revoke tok_0123456789
```

| Escopo | Permite |
| --- | --- |
| `read` | listar tools e chamar as que só leem (`readOnlyHint`), ler visão geral, settings e documentação |
| `write` | chamar tools que criam, alteram ou apagam |
| `admin` | gerenciar settings, credenciais, tokens e clientes OAuth pela API |

O valor (`{{bin}}_` seguido de 32 caracteres) aparece uma vez, na criação ou na rotação. O cofre guarda só o SHA-256. Envie como `Authorization: Bearer <token>`.

No painel, o botão `New token` da página `/tokens` abre a criação guiada pelo uso: a pessoa escolhe onde vai usar a chave (Claude Code, Codex, n8n, script ou CI, ou outro cliente), confere o nome que ela mesma dá, o nível de acesso e a validade já sugeridos, e termina com a chave gerada pelo sistema, exibida uma única vez, ao lado da configuração pronta do cliente e do teste da chave em `/mcp`. Fechar sem copiar pede confirmação, porque a chave não volta a aparecer.

## MCP por HTTP

`/mcp` responde ao transporte Streamable HTTP sem sessão: cada `POST` monta um servidor com as mesmas tools, resources e prompts do modo stdio e responde em JSON. `GET` e `DELETE` respondem 405. Sem token, a resposta é 401 com `WWW-Authenticate` apontando para os metadados do recurso.

## API HTTP

| Rota | Escopo | Função |
| --- | --- | --- |
| `GET /healthz` | público | saúde do servidor, nome e versão |
| `GET /api/v1/session` | público | sessão atual e se falta o primeiro usuário |
| `POST /api/v1/session` | público | login (grava o cookie) |
| `DELETE /api/v1/session` | sessão | logout |
| `POST /api/v1/setup` | público, sem usuários | cria o primeiro usuário com o código de setup |
| `GET /api/v1/about` | público | identidade do binário |
| `GET /api/v1/openapi.json` | público | descrição OpenAPI 3.1 |
| `GET /api/v1/overview` | `read` | URLs, autenticação, doctor e contagens |
| `GET /api/v1/doctor` | `read` | diagnóstico do servidor |
| `GET /api/v1/docs` | `read` | documentação embutida em Markdown |
| `GET /api/v1/tools` | `read` | tools com o JSON Schema de entrada |
| `POST /api/v1/tools/<name>` | `read` ou `write` | chama a tool; o corpo é o objeto de argumentos |
| `GET /api/v1/cli` | `read` | o CLI como documento OpenCLI: comandos, argumentos, opções e códigos de saída |
| `GET /api/v1/mcp` | `read` | catálogo MCP: tools, resources e prompts |
| `GET /api/v1/config` | `read` | keys de settings com valores em vigor |
| `PUT /api/v1/config` | `admin` | grava uma key (`{ key, value }`) |
| `GET`, `PUT /api/v1/credentials` | `admin` | nomes com valores mascarados; grava uma credencial |
| `DELETE /api/v1/credentials/<name>` | `admin` | remove uma credencial |
| `GET`, `POST /api/v1/tokens` | `admin` | lista e cria tokens |
| `DELETE /api/v1/tokens/<id>` | `admin` | revoga um token |
| `GET /api/v1/oauth/clients` | `admin` | clientes OAuth |
| `DELETE /api/v1/oauth/clients/<id>` | `admin` | desconecta um cliente |

As páginas `/cli`, `/exit-codes`, `/tools` e `/console` do painel são a documentação de recursos para a pessoa: elas leem `/api/v1/cli`, `/api/v1/mcp` e o OpenAPI, gerados dos registros. Comando, parâmetro, tool ou rota nova aparece nelas sem editar a web; confira a página depois de criar um parâmetro.

A página `/docs` mostra os guias sem repetir essas páginas: `web/lib/panel-docs.ts` tira as seções de options, de commands e a referência gerada, que estão em `/cli`, e troca a tabela de exit codes por um link. `--skill` e `GET /api/v1/docs` continuam com o texto completo. Ao renomear uma dessas seções em `docs/`, atualize o nome no arquivo.

Erros respondem `{ "error": { "code", "message", "issues"? } }`. Tokens OAuth valem só em `/mcp`; a API aceita a sessão do navegador ou um token de API.

## Segurança

- Cabeçalhos em toda resposta: CSP restrito à origem do servidor, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `X-Content-Type-Options: nosniff` e `Cross-Origin-Opener-Policy: same-origin`.
- Escritas com cookie exigem `Origin` igual à URL pública ou ao endereço usado pelo navegador (proteção contra CSRF).
- CORS só para a URL pública e para `server.allowed_origins`; os endpoints de descoberta e de token do OAuth respondem a qualquer origem.
- Limites de corpo (1 MiB) e de tempo nas requisições do servidor.
- Teto de pedidos OAuth pendentes em memória e limite de tentativas em login, setup, `/oauth/authorize`, `/oauth/register` e `/oauth/token`.
- O limite por endereço só usa `X-Forwarded-For` com `server.trust_proxy` ativo e a conexão vinda desta máquina ou de uma rede privada, como a do Docker. Vale só o último IP da lista, escrito pelo proxy: quem faz o pedido pode inventar os outros.
- Comparação de segredos em tempo constante; nenhum segredo aparece em log, erro ou listagem.

## Administração

Pelo CLI:

| Command | Opções | Função |
| --- | --- | --- |
| `{{bin}} serve` | `--host`, `--port`, `--public-url`, `--open` | Sobe o painel web, `/api/v1`, `/mcp` e OAuth 2.1. |
| `{{bin}} server status` | globais | Mostra endereço configurado, estado do servidor e contagens de acesso. |
| `{{bin}} server connect` | globais | Confere HTTPS, porta 443, `/healthz`, OAuth e `/mcp` na URL pública. |
| `{{bin}} server user set <username>` | `--stdin`, `--generate` | Cria um usuário ou troca a senha. |
| `{{bin}} server user list` | globais | Lista usuários com criação e último login. |
| `{{bin}} server user remove <username>` | globais | Remove o usuário e encerra sessões e conexões OAuth dele. |
| `{{bin}} server token create <name>` | `--scope`, `--expires` | Cria um token de API e imprime o valor uma vez. |
| `{{bin}} server token list` | globais | Lista tokens sem valores. |
| `{{bin}} server token rotate <id>` | `--expires` | Gera valor novo e invalida o antigo na mesma gravação. |
| `{{bin}} server token revoke <id>` | globais | Revoga um token de API pelo id. |
| `{{bin}} server oauth list` | globais | Lista clientes OAuth e estado de conexão. |
| `{{bin}} server oauth revoke <client-id>` | globais | Desconecta um cliente OAuth e revoga seus tokens. |
| `{{bin}} server reset-auth` | `-y`, `--yes` | Remove todos os usuários, tokens e conexões OAuth, preservando credenciais. |

A tool MCP `server_status` devolve o endereço configurado, se o servidor responde e as contagens de autenticação sem segredos.

### Administrar pela TUI

Quem prefere o terminal interativo administra o modo web pelas abas **Server** e **Access** (`{{bin}} tui --tab server` ou `{{bin}} tui --tab access`), mesmo com o servidor parado:

- **Server**: mostra endereço de escuta, estado (`running` ou `stopped`), URL pública, URL do MCP e contagens de usuários, tokens e clientes conectados. `u` edita `server.public_url`, `c` copia a URL do MCP, `r` testa `/healthz` de novo e `a` abre a aba Access.
- **Access**: gerencia usuários (`a` cria, `p` troca ou gera senha, `d` remove com aviso extra ao apagar o último), tokens de API (`a` cria com escopos e validade, `o` rotaciona, `d` revoga) e conexões OAuth (`d` desconecta). Toda ação destrutiva pede confirmação, operações lentas (como argon2id) rodam em segundo plano sem travar o teclado e senhas geradas ou tokens novos aparecem uma única vez no diálogo `Secret`, ocultos até `v` e com `c` para copiar.

Os detalhes das abas e teclas estão em [tui.md](tui.md).

## Roteiro no navegador

O roteiro com Playwright sobe o binário compilado em uma pasta temporária e cobre setup, login, tokens, tools, console da API, settings, consentimento OAuth e logout. Ele confere as larguras 1440, 768 e 360 nos temas claro e escuro, sem estouro horizontal e sem erro no console do navegador. Ele fica fora do `make validate`.

```bash
make build
make web
(cd web && node tests/browser.mjs)
```

O roteiro lê o nome do projeto em `termfy.toml` e usa uma pasta de dados temporária. As capturas vão para uma pasta nova, informada no fim. Troque a pasta com a variável `WEB_CAPTURES` e o binário com `WEB_TEST_BIN`.
