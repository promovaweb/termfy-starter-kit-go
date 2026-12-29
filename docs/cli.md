# CLI

## Convenções

- `{{bin}} <command> [subcommand] [arguments] [options]`.
- Options aceitam `--key value` e `--key=value`. Não há agrupamento de flags
  curtas (`-abc`).
- `--` encerra a leitura de options; o que vem depois é argument.
- Options globais valem em qualquer posição, antes ou depois do command.
- Sem argumentos, em terminal interativo, o binário abre a TUI. Sem TTY,
  imprime o help e sai com exit code 2.
- Toda saída de dados vai para stdout. Avisos, progresso e erros em modo
  texto vão para stderr.
- Nomes de commands, subcommands, options, arguments, keys e campos de saída
  são em inglês. Mensagens do binário também.

## Options globais

| Option | Efeito |
| --- | --- |
| `-h`, `--help` | Help do command atual. Exit code 0. |
| `-V`, `--version` | Imprime `{{bin}} <version>`. Exit code 0. |
| `--json` | Saída em JSON com envelope estável. Erros também saem em JSON, em stdout. |
| `--skill [topic]` | Documentação embutida. Topics: `cli`, `tui`, `mcp`, `web`, `config`, `exit-codes`, `reference`. |
| `--opencli` | Descrição OpenCLI 0.1 da árvore de commands em JSON. |
| `--no-color` | Desliga cores ANSI. `NO_COLOR=1` tem o mesmo efeito. |

## Saída em texto e em JSON

Texto é o padrão quando `output.format` em `settings.toml` é `text`. Com
`--json`, ou com `output.format = "json"`, a saída segue este envelope:

```json
{ "ok": true, "command": "{{bin}} config get", "data": { "key": "tui.theme", "value": "terminal" } }
```

Em erro:

```json
{
  "ok": false,
  "command": "{{bin}} credentials get",
  "error": { "code": 4, "name": "CREDENTIALS", "message": "Credential \"x\" not found.", "details": { "name": "x" } }
}
```

O exit code do processo é sempre o mesmo de `error.code`. Um agente deve ler
os dois: o envelope para a mensagem e o code para a classe da falha.

## Commands do esqueleto

| Command | Função |
| --- | --- |
| `tui [--tab <tab>]` | Abre a TUI. Exige TTY. |
| `about` | Version, executable, runtime, platform e credits. |
| `config list\|get\|set\|unset\|path\|schema` | Preferências em `settings.toml`. |
| `credentials set\|get\|list\|remove\|status\|clear\|rotate-key` | Cofre cifrado em `credentials.json`. |
| `mcp [--list]` | Servidor MCP via stdio, ou listagem do que ele registra. |
| `serve` | Sobe o modo web: API HTTP `/api/v1`, MCP em `/mcp` e OAuth 2.1. |
| `skill [topic]` | Mesmo efeito de `--skill`. |
| `doctor` | Confere runtime Go, TTY, pasta, settings, chave e cofre. |
| `completion <shell>` | Gera script para `bash`, `zsh` ou `fish`. |
| `server status` | Endereço configurado, se o servidor responde e contagens de autenticação. |
| `server connect` | Confere HTTPS, porta 443, `/healthz`, OAuth e `/mcp` na URL pública. |
| `server user set\|list\|remove` | Usuários do app web no cofre cifrado. |
| `server token create\|list\|rotate\|revoke` | Tokens de API para `/api/v1` e `/mcp`. |
| `server oauth list\|revoke` | Clientes OAuth conectados a `/mcp`. |
| `server reset-auth` | Apaga usuários, tokens e conexões OAuth. |

## Como adicionar um command

1. Crie `internal/cli/commands/<name>.go` devolvendo um `*cli.Command`.
2. Preencha `Name`, `Description`, `Arguments`, `Options`, `Examples` e
   `ExitCodes`. Toda option precisa de `Description`, pois ela aparece no
   `--help`, no `--skill` e no OpenCLI.
3. Implemente `Run(ctx)` devolvendo `cli.Result{Data, Text/TextFunc, Code}`.
   Retorne `*app.Error` (ou `app.Err*`) para falhas previstas, com o exit code
   certo.
4. Registre o command em `internal/cli/commands/root.go`.
5. Rode `make test`, `make opencli` e confira `docs/opencli.json`.

Segredos nunca entram por argument de linha de comando. Leia pelo stdin ou
por `cli.ReadSecret()`; grave com `config.SetCredential()`; recupere com
`config.GetCredential()`, que devolve exit code 4 quando o valor não existe.

## Diagnóstico e completion

`{{bin}} doctor` confere Go 1.27 ou superior, TTY de stdin/stdout, pasta de
dados com 0700, leitura de `settings.toml`, origem da master key, decifragem
do cofre, versão e plataforma. Cada linha usa ✓, ! ou ✗. Em JSON, `data`
contém `{ checks, ok }`; cada check tem `name`, `status` e `detail`. Ausência
de TTY ou de arquivos ainda não criados gera `warn`. Uma verificação com
`fail` produz exit code 3; as demais retornam 0. O diagnóstico não cria
arquivos nem mostra segredos.

`{{bin}} completion <shell>` imprime o script em stdout. O argument `shell`
aceita `bash`, `zsh` ou `fish`; subcommands, options locais e globais e valores
de enum vêm do registry. Com `--json`, `data` contém `{ shell, script }`. O
script Zsh usa `compdef` e `compadd`, sem `bashcompinit`. Instale na sessão
atual ou acrescente a linha ao arquivo de inicialização:

```bash
eval "$({{bin}} completion bash)"
eval "$({{bin}} completion zsh)"
# fish
{{bin}} completion fish | source
```

`{{bin}} --skill reference` retorna somente a referência gerada, com commands,
arguments, options e exit codes. `skill reference` tem o mesmo resultado, sem
os capítulos da documentação.

Os commands completos do modo web são `serve`, `server`, `server status`, `server connect`, `server user`, `server user set`, `server user list`, `server user remove`, `server token`, `server token create`, `server token list`, `server token rotate`, `server token revoke`, `server oauth`, `server oauth list`, `server oauth revoke` e `server reset-auth`. Os detalhes ficam em [web.md](web.md).
