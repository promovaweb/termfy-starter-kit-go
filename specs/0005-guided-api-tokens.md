# Guided API tokens

Status: done

## Goal

Quem cria uma API key no painel sabe onde vai usá-la, mas hoje precisa
traduzir isso em permissões e montar sozinho a configuração do cliente. A
criação passa a começar pelo uso e a terminar com a configuração pronta.

## Behavior

O botão `New token` da página `/tokens` abre um diálogo com três etapas, com
o progresso visível (`1 Where`, `2 Access`, `3 Connect`).

1. **Where will you use it?** Cinco cartões de escolha única: `Claude Code`,
   `Codex`, `n8n`, `Script or CI` e `Something else`, cada um com uma linha
   de explicação. Escolher um cartão leva à etapa 2 com os valores sugeridos.
2. **Access.** Nome, nível de acesso e validade, já preenchidos.
   - Nome: é da pessoa, primeiro campo da etapa e obrigatório. A sugestão já
     vem selecionada, para digitar por cima: `claude-code`, `codex`, `n8n`, `ci` ou vazio em `Something else`.
     Se já existe um token com o nome, sugere o próximo livre (`n8n-2`).
   - Acesso, uma escolha entre três níveis: `Read only` (`read`),
     `Read and change` (`read`, `write`) e `Full administration` (`read`,
     `write`, `admin`). O último mostra um aviso: quem tiver a chave gerencia
     tokens, settings e credenciais.
   - Validade: 30 dias, 90 dias, 1 ano ou nunca. `Never` mostra uma linha
     dizendo que a chave vale até ser revogada. A data do vencimento aparece
     por extenso ao lado da escolha.
   - `Back` volta à etapa 1. Trocar de uso refaz as sugestões; voltar e
     escolher o mesmo uso preserva o que a pessoa editou.
3. **Connect.** O token, sempre gerado pelo sistema e exibido uma única vez,
   com o nome dado pela pessoa no título (`"n8n" is ready`). Não existe campo
   para digitar um token, e a tela avisa que ele não volta a aparecer.
   Junto dele fica a configuração do cliente
   com a chave e o endereço MCP reais, em blocos com botão de copiar.
   `Test the key` chama `tools/list` em `/mcp` com a chave e mostra o
   resultado: quantas tools ela enxerga, ou o erro com o que fazer. O teste
   usa só a chave, sem a sessão do navegador.
   Quando o endereço é da própria máquina (`localhost`, `127.0.0.1`), um
   aviso diz que outro computador não alcança o servidor e leva a
   `/settings#public-address`.
   Fechar sem ter copiado a chave pede confirmação, porque ela não aparece
   de novo.

| Uso | Acesso | Validade | Configuração mostrada |
| --- | --- | --- | --- |
| Claude Code | Read and change | 90 dias | `claude mcp add --transport http <bin> <mcpUrl> --header "Authorization: Bearer <token>"` |
| Codex | Read and change | 90 dias | `export <BIN>_API_TOKEN=<token>` e `codex mcp add <bin> --url <mcpUrl> --bearer-token-env-var <BIN>_API_TOKEN` |
| n8n | Read and change | 1 ano | campos do node MCP Client Tool: Endpoint, Server Transport `HTTP Streamable`, Authentication `Bearer Auth` e o token |
| Script or CI | Read only | 90 dias | `curl -H "Authorization: Bearer <token>" <origin>/api/v1/tools` |
| Something else | Read only | 90 dias | o cabeçalho `Authorization` e o JSON `mcpServers` |

Falha ao criar mantém a etapa 2 com o que foi digitado e o erro no topo.

## Design

- `web/lib/token-guide.ts` (novo): lógica pura, sem React. Usos, sugestões,
  nome livre, conversão entre nível e scopes, validade e blocos de
  configuração por cliente.
- `web/components/app/create-token.tsx` (novo): o diálogo em etapas, que sai
  de `web/pages/tokens.tsx`.
- `web/lib/api.ts`: `testToken(token)`, com `credentials: "omit"` e `POST`
  em `/mcp`.
- `GET /api/v1/overview` fornece `about.bin`, `server.mcpUrl` e
  `server.publicUrl`. O contrato de `POST /api/v1/tokens` não muda.
- A chave vive só no estado do diálogo e sai da memória ao fechar. Nada de
  `localStorage`, URL ou log.

## Surface

Nenhuma mudança de superfície: a página `/tokens` já faz parte do kit, e
CLI, TUI, API HTTP e MCP continuam iguais.

## Tasks

- [x] Lógica de uso, sugestões e configuração em `web/lib/token-guide.ts` #termfy-web
- [x] Diálogo em três etapas na página `/tokens` #termfy-web
- [x] Teste da chave em `/mcp` sem a sessão #termfy-web
- [x] Seção de tokens de `docs/web.md` com o fluxo novo #termfy-docs

## Tests

- [x] `go run ./tools/webbuild test`: sugestões por uso, nome livre, níveis e blocos de configuração
- [x] `node tests/browser.mjs`: cria pelo uso, testa a chave, confirma o fechamento sem cópia, em 1440 e 360
- [x] `make validate` sem falhas

## Notes

- 2026-12-29: Luiz escolheu a criação guiada pelo uso, entre três caminhos.
- 2026-12-29: Luiz pediu nome dado pela pessoa e token gerado pelo sistema,
  exibido uma única vez.
- 2026-12-30: na revisão, o n8n passou a mostrar o Endpoint e uma instrução, sem
  repetir o token. A cópia funciona também em HTTP sem TLS (`web/lib/clipboard.ts`).
- 2026-12-29: sintaxe de `claude mcp add` e `codex mcp add` conferida no
  `--help` dos dois CLIs instalados.
