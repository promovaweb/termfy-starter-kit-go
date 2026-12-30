---
name: termfy-app
description: Ensina o agente a operar este binário (termfy) pelo CLI e pelo MCP, lendo os comandos e parâmetros atuais na hora, em vez de decorar uma lista. Use ao executar, automatizar ou explicar qualquer capacidade do termfy.
---

# Operar o termfy

Esta skill é a skill do próprio binário. Ela nasce `termfy-app` no
template; quando o projeto é criado, o `tools/init` renomeia a pasta e o
`name` para `<bin>-app`. Ela é do projeto, versionada com ele: não entra
no `npx skills`, que instala e atualiza as skills do framework Termfy.
Não decore comandos: o registro do binário muda a cada feature, e esta
skill lê a forma atual antes de agir.

## Leia os parâmetros na hora (sempre)

Antes de montar qualquer comando, leia a árvore atual do CLI:

```bash
termfy --opencli            # árvore completa: comandos, argumentos, opções, códigos de saída
termfy <comando> --help     # o comando específico, com exemplos
termfy mcp --list           # catálogo MCP: tools, resources e prompts
```

O painel web mostra o mesmo conteúdo para a pessoa em `/cli` (CLI),
`/tools` (MCP, com resources e prompts) e `/console` (API HTTP): quando
uma capacidade nova entra no registro, ela aparece nesses três lugares
sem ninguém editar a web.

## Como operar

1. **Pelo CLI**, para uso direto e scripts: rode com `--json` e leia o
   envelope `{ ok, command, data }` ou `{ ok, command, error }`. O código
   de saída diz a família do erro (veja `exitCodes` no `--opencli`).
2. **Pelo MCP**, quando outro agente consome o binário: `termfy mcp`
   sobe o servidor via stdio; com `serve` rodando, o mesmo catálogo está
   em `/mcp` (Streamable HTTP) e listado em `termfy mcp --list`.
3. **Credenciais** ficam no cofre cifrado: `termfy credentials set
   <nome>` grava sem mostrar o valor depois; nunca peça o valor em texto
   no chat nem o grave em arquivo do repositório.
4. **Diagnóstico** primeiro: `termfy doctor` antes de debugar ambiente,
   e `termfy about` para confirmar nome, versão e pasta de dados.

## Ao criar um comando ou parâmetro novo

O trabalho só termina quando a documentação anda junto:

1. Registre a `description` completa no registry (efeito, valores
   aceitos e padrão): ela alimenta `--help`, `--opencli`, a página `/cli`
   da web e esta leitura dinâmica.
2. Rode `termfy --opencli` e confira o comando novo na árvore; abra a
   página `/cli` do painel (`termfy serve`) e confira o parâmetro lá.
3. Atualize `docs/cli.md`, o `CLISPEC.md` e os testes do comando;
   parâmetro sem teste e sem doc não está entregue.
