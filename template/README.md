# Stubs

Modelos para estender o binário. Cada arquivo compila dentro do repositório
com a build tag `termfytemplate`, então eles servem de teste de contrato:
quando a API interna muda, o teste com a tag denuncia o stub quebrado.

```bash
go test -tags termfytemplate ./template/...
```

| Stub | Copiar para | Registrar em |
| --- | --- | --- |
| `command/example.go` | `internal/cli/commands/<name>.go` | `Root` em `internal/cli/commands/root.go` |
| `screen/example.go` | `internal/tui/screens/<id>.go` | `All` em `internal/tui/screens/registry.go` |
| `tool/example.go` | `internal/mcpserver/tools_<name>.go` | `buildToolDefs` em `internal/mcpserver/server.go` |
| `db/database.go` | `internal/db/database.go` | nenhum: commands, tools e screens chamam `OpenDatabase` |
| `db/migrations/*.sql` | `internal/db/migrations/` | ordem pelo número do arquivo |
| `db/command.go` | `internal/cli/commands/db.go` | `Root` em `internal/cli/commands/root.go` |
| `db/repository.go` | `internal/db/<resource>.go` | nenhum: funções importadas por quem usa a tabela |
| `db/repository_test.go` | `internal/db/<resource>_test.go` | nenhum |

Depois de copiar, troque os imports `template/` pelo novo local e remova a
linha `//go:build termfytemplate` de cada arquivo copiado.

O esqueleto não tem banco de dados. Os stubs de `db/` só entram quando a
pessoa pede armazenamento e uma spec descreve as tabelas; a skill
`termfy-database` conduz a cópia. O banco fica em `~/.<bin>/data.db`, usa
`modernc.org/sqlite` (Go puro, sem CGO) e muda de schema só por migrations:
uma por arquivo, numeradas a partir de 1, nunca editadas depois de
publicadas, com a versão aplicada em `PRAGMA user_version`. As migrations
são arquivos SQL embutidos com `go:embed`, então o build as carrega no
executável; o binário não lê SQL do disco. Ele recusa um banco mais novo que
ele e, antes de aplicar migrations num banco que já tem schema, copia o
arquivo para `data.db.v<versão>.bak`. As tabelas ficam descritas na spec que
as criou.
