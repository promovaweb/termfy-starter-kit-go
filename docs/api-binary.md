# Um binário para qualquer API: passo a passo

Este guia leva você da documentação de um sistema (ou do `openapi.yaml`
dele) a um binário pronto, com commands de CLI por recurso, tools MCP,
uma API HTTP própria, o client HTTP com a credencial no cofre e a
documentação dos recursos no painel web. Quem executa é o seu agente de código, pelas skills
`termfy-api-import`, `termfy-api` e `termfy-command-set`, coordenadas
pela skill `termfy`, que é a única que você chama. Você aprova dois momentos: a proposta de commands
e a conferência antes da release.

## Antes de começar

- Um projeto criado a partir do template (ou o próprio starter kit,
  para experimentar).
- A documentação da API em uma destas formas: arquivo OpenAPI ou
  Swagger (JSON ou YAML), coleção Postman, URL da página de referência,
  PDF ou o texto colado no prompt.
- Uma credencial real da API, para o fim do passo 5. Nunca cole o token
  no prompt: ele entra pelo cofre.

## Passo 1: crie o projeto e cole o prompt

Crie o repositório pelo template e abra um terminal na pasta dele. Um
prompt basta, chamando a skill `termfy`; ajuste o nome do binário, a fonte
e o recorte. Cada agente chama a skill de um jeito:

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

As aspas simples importam: com aspas duplas, o shell trocaria `$termfy` por
uma variável vazia. Com o agente já aberto, cole só o que está entre as
aspas. No Muse Code e no Antigravity, aceite o diálogo de confiança da
pasta, porque sem ele as skills do projeto não são carregadas.

## Passo 2: confira a leitura da documentação

O agente lê a documentação inteira antes de propor qualquer coisa e
extrai: recursos e endpoints, parâmetros de path e de query, corpo das
escritas, `securitySchemes`, `servers`, paginação, rate limit e erros.
O que a documentação não disser fica marcado como dúvida na spec, não
como chute. Se a fonte for um `openapi.yaml`, confira com ele a contagem:

```text
Recursos encontrados: orders (5 endpoints), customers (3), products (4).
Autenticação: bearer token. Servers: https://api.loja.example/v1.
```

## Passo 3: aprove a proposta de commands

Antes de existir código, o agente mostra a tabela de mapeamento e você
aprova, corta ou renomeia:

| Na API | No binário |
| --- | --- |
| Recurso (`/orders`) | Grupo de commands (`orders`) |
| `GET /orders` | `orders list`, a tool `orders_list` e a rota `POST /api/v1/tools/orders_list` |
| `GET /orders/{id}` | `orders show <id>` (argumento obrigatório) |
| `POST /orders` | `orders create` com `--campo valor` ou `--input arquivo.json` |
| Query (`page_size`) | Option `--page-size`, com padrão e valores da doc |
| `securitySchemes` | Credencial no cofre (`<servico>.token`, `api_key`) |
| `servers[0].url` | Setting `<servico>.baseUrl` |
| Paginação e rate limit | Implementados no client, descritos no Design da spec |

Escritas entram só para os recursos que você citar; o resto fica
registrado como evolução futura. Tools que mudam dados pedem o escopo
`write`.

## Passo 4: acompanhe o CLISPEC e a spec

Se o projeto ainda não tem `CLISPEC.md`, o agente cria um pela
`termfy-clispec` com o propósito, os públicos e o que fica fora. Depois
grava `specs/NNNN-slug.md` com a Surface (um item por command, tool,
setting e credencial), o Behavior (saída em texto e `--json`, erros por
command), o Design (client, paginação, retries) e as Tasks com a tag da
skill de cada entrega, e registra a spec no índice do `CLISPEC.md`. A
spec é o contrato: se algo mudar no caminho, ela é revisada antes do
código. Ao fechar, a Surface aprovada é aplicada às tabelas do
`CLISPEC.md`, que passa a ser o mapa do binário.

## Passo 5: implementação, na ordem

1. **Settings e credenciais** (`termfy-config`): `<servico>.baseUrl`
   com o `servers[0].url` como padrão e o nome da credencial.
2. **Client HTTP** (`termfy-api`): funções tipadas por recurso, timeout
   por tentativa, retries só onde repetir não duplica efeito e erros da
   API virando o exit code 5 (rede ou API), 4 (credencial) e 6 (não
   encontrado), sem vazar token em mensagem.
3. **Commands e tools** (`termfy-command-set`), um recurso por vez:
   command, tool MCP espelhada e testes contra um servidor HTTP local.
4. **Credencial real**, uma vez, pelo cofre:

   ```bash
   loja credentials set loja.token
   ```

## Passo 6: confira as superfícies geradas

Nada aqui é escrito à mão: as páginas leem os registros do binário.

```bash
loja --help                 # os grupos novos estão no registry
loja orders list --json     # envelope { ok, command, data }
loja mcp --list             # tools, resources e prompts
loja serve                  # painel web
```

No painel, confira `/cli` (cada command com argumentos e opções),
`/tools` (as tools e, ao fim, resources e prompts) e `/console` (as
rotas da API). Command ou parâmetro que não aparece nessas páginas está
sem `description` no registro ou fora dele.

## Passo 7: ajuste a API do seu binário

O binário também é uma API HTTP. Com `loja serve`, toda tool já responde em
`/api/v1/tools/<nome>` com um API token do painel:

```bash
curl -X POST http://127.0.0.1:<porta>/api/v1/tools/orders_list \
  -H "Authorization: Bearer $LOJA_TOKEN" \
  -H 'Content-Type: application/json' -d '{}'
```

Quando outro sistema precisar de um endereço, formato ou combinação de
dados diferente, peça uma rota sua. A skill `termfy` registra o pedido numa
spec e a `termfy-web` cria a rota com o scope de acesso, o teste e a
descrição no OpenAPI:

```text
Crie a rota GET /api/v1/orders/late, que devolve os pedidos atrasados com
o nome e o telefone do cliente. Scope de leitura.
```

| Você quer | Como fica |
| --- | --- |
| chamar uma tool por HTTP | `POST /api/v1/tools/orders_list`, criada junto com a tool |
| uma rota sua, com outro formato ou juntando dados | peça ao agente, por exemplo `GET /api/v1/orders/late` |
| importar a API em outro sistema | `GET /api/v1/openapi.json`, com as tools e as rotas próprias |

## Passo 8: teste e publique

```bash
make validate
(cd web && node tests/browser.mjs)
```

Com tudo verde, a release sai pela `termfy-release`: tag, binários das
cinco plataformas, checksums e, quando o projeto usa o compose, a
imagem Docker com a mesma versão (veja `docs/docker.md`).

## Depois de pronto

O binário se opera como qualquer projeto Termfy: `loja orders list`
para a pessoa, `--json` para scripts, `loja mcp` para agentes e
`loja serve` para o painel. A skill do próprio binário, em
`skills/<bin>-app`, ensina agentes novos a operá-lo lendo os parâmetros
atuais com `--opencli` e `mcp --list`, sem lista decorada: quando um
command novo entra, a skill continua certa.
