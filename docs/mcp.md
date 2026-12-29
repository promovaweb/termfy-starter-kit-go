# MCP

`{{bin}} mcp` transforma o processo em um servidor Model Context Protocol
sobre stdio. Nada mais é escrito em stdout; diagnósticos vão para stderr.
O fim do stdin encerra o servidor com código 0 e o Ctrl+C encerra de forma limpa.

## Configuração nos clientes

Substitua `/absolute/path/{{bin}}` pelo caminho completo do binário
compilado. O template não grava configurações dos clientes automaticamente.
Para desenvolvimento, use o caminho completo do Go em `command` e
`["run", "/absolute/path/project", "mcp"]` em `args` somente quando o cliente
aceitar executar o pacote; o caminho recomendado é o binário compilado.

### Claude Code

No projeto, use `.mcp.json`:

```json
{ "mcpServers": { "{{bin}}": { "command": "/absolute/path/{{bin}}", "args": ["mcp"] } } }
```

Também pode registrar com
`claude mcp add --scope project {{bin}} -- /absolute/path/{{bin}} mcp`.

### Codex

No projeto confiável, use `.codex/config.toml`:

```toml
[mcp_servers.{{bin}}]
command = "/absolute/path/{{bin}}"
args = ["mcp"]
```

### Antigravity CLI

No projeto, crie a pasta `.agents/plugins/{{bin}}/` com estes dois arquivos.
O `plugin.json` identifica o plugin:

```json
{ "name": "{{bin}}" }
```

O `mcp_config.json` configura o servidor:

```json
{
  "mcpServers": {
    "{{bin}}": { "command": "/absolute/path/{{bin}}", "args": ["mcp"] }
  }
}
```

O agy descobre plugins em `.agents/plugins/`. Um `.mcp.json` solto na
raiz não configura o agy. Confira se o plugin está habilitado no cliente.
Como alternativa global, rode `agy mcp add {{bin}} /absolute/path/{{bin}} mcp`
ou acrescente o mesmo objeto `mcpServers` em
`~/.gemini/config/mcp_config.json`. Preserve as entradas existentes.
Use o caminho completo do executável e escolha um escopo para evitar
registrar o mesmo servidor duas vezes.

Ao configurar o projeto para os três agentes, mantenha os mesmos nomes,
commands, arguments e variáveis em `.mcp.json`, `.codex/config.toml`
e no plugin. Depois, confirme a conexão e chame a tool `skill` no cliente.

## Tools

| Tool | Entrada | Saída |
| --- | --- | --- |
| `doctor` | nenhuma | `{ checks, ok }`; `isError: true` se houver `fail` |
| `about` | nenhuma | identidade, runtime, plataforma, pasta de dados e créditos |
| `exit_codes` | nenhuma | tabela de exit codes |
| `skill` | `topic?` (`cli`, `tui`, `mcp`, `web`, `config`, `exit-codes`, `reference`) | documentação em Markdown |
| `config_list` | nenhuma | keys de settings.toml em vigor e o schema |
| `config_get` | `key` | valor da key; `isError` quando não existe |
| `credentials_status` | nenhuma | file, master key source, count e names |
| `server_status` | nenhuma | host, port, publicUrl, mcpUrl, running, runningVersion e contagens de autenticação |

Todas as tools do kit declaram `readOnlyHint: true`, porque nenhuma grava.
Uma tool sem `annotations` conta como escrita e exige o escopo `write`.
Cada campo de entrada tem descrição no schema. As tools com saída
estruturada devolvem o mesmo objeto em `content` (texto JSON) e em
`structuredContent`, e declaram o `outputSchema` correspondente.
Falha prevista, como uma key inexistente, volta com `isError: true`
e sem detalhe interno do erro.

Nenhuma tool devolve o valor de uma credencial, e nenhuma tool grava. Escrita
continua no CLI, onde há confirmação humana.

## Resources

| URI | Conteúdo |
| --- | --- |
| `{{bin}}://about` | identidade em JSON |
| `{{bin}}://exit-codes` | exit codes em JSON |
| `{{bin}}://skill` | documentação completa em Markdown |
| `{{bin}}://skill/{topic}` | uma seção; o template lista os topics e completa o nome do topic |

## Prompts

| Prompt | Arguments | Função |
| --- | --- | --- |
| `operate` | `task` | instrui o agente a ler `skill cli` e executar a task pelo CLI com `--json` |

## Listar sem iniciar

```bash
{{bin}} mcp --list
{{bin}} mcp --list --json
```

A lista sai da mesma declaração que registra o servidor, então o catálogo
e a descoberta pelo protocolo nunca divergem.

## Testar

```bash
npx @modelcontextprotocol/inspector {{bin}} mcp
```

O Inspector abre uma página local para chamar tools, ler resources e
inspecionar as mensagens JSON-RPC.

## Como adicionar uma tool

1. Crie `internal/mcpserver/tools_<grupo>.go` seguindo o padrão dos arquivos existentes.
2. Declare o `inputSchema` em JSON e descreva cada campo. A description da tool diz quando usar e o que ela devolve.
3. Devolva `content` em texto e, quando a saída for estruturada, `structuredContent` com o mesmo objeto e o `outputSchema` correspondente.
4. A declaração única entra no registro do servidor e no catálogo de `mcp --list` ao mesmo tempo.
5. Registre o grupo em `buildToolDefs` em `internal/mcpserver/server.go`.
6. Teste com o Inspector e com `go test ./...`.

Nomes de tools usam `snake_case`. Tools que gravam ou chamam APIs externas
precisam dizer isso na description e nunca devem ecoar segredos na resposta.

A tool `doctor` usa a mesma coleta do command CLI: confere runtime, terminal,
permissões da pasta, settings, origem da chave e leitura do cofre. Não grava
arquivos e não retorna valores de credenciais. Cada check traz `name`,
`status` (`ok`, `warn` ou `fail`) e `detail`.
