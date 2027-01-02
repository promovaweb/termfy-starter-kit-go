# Instruções para agentes

Este repositório é o starter kit do Termfy: um binário em Go com quatro modos
no mesmo executável. Sem argumentos abre a TUI; com argumentos roda como CLI
com saída em texto ou `--json`; `<bin> mcp` vira servidor Model Context
Protocol via stdio; `<bin> serve` sobe o painel web, a API HTTP, o MCP por
HTTP e o OAuth 2.1. Ele é um template do GitHub; projetos derivados herdam
esta estrutura.

As skills que ensinam a evoluir este projeto vêm do framework
[`promovaweb/termfy`](https://github.com/promovaweb/termfy) e estão
instaladas em `.agents/skills/termfy-*` (com links em `.claude/skills/`),
registradas em `skills-lock.json`. Para setup ou manutenção das skills, use
`termfy-init` no modo correspondente. Execute os comandos internos pelo
agente; não transfira esse trabalho ao usuário.

A skill do próprio binário fica em `skills/termfy-app/SKILL.md`: ela ensina
agentes a operar o binário lendo os parâmetros atuais com `--opencli` e
`mcp --list`. O `tools/init` renomeia a pasta e o nome para `<bin>-app` ao
criar o projeto.

Toda cor da TUI vem da paleta do terminal. Use os 16 slots ANSI ou as cores
padrão de texto e fundo, inclusive em menus, seleção e estados.

A navegação com `Tab` é obrigatória em toda a interface. Percorra menu,
controles do conteúdo e rodapé em ordem visual, com foco visível.
`Shift+Tab` percorre a ordem inversa e `Enter` ativa o controle focado. Um
diálogo aberto mantém o percurso dentro dele e devolve o foco ao fechar.
Teste os dois sentidos e o retorno ao início.

Apresente cada atalho visível em tamanho normal, na linha do rótulo, com
negrito e contraste invertido pelo badge de atalho da TUI, inclusive nas
abas, no rodapé, nos botões, na ajuda, na paleta e nos diálogos. A tecla
registrada e os comandos para copiar continuam literais.

## Idioma

- Todo o código é em inglês: nomes de arquivos, identificadores, comentários,
  mensagens do binário, commands, options, arguments, keys de configuração e
  campos do `--json`.
- Documentação para pessoas (`README.md`, `docs/`, `CHANGELOG.md`, este
  arquivo) é em português do Brasil, com os termos técnicos em inglês
  preservados (`build`, `stdin`, `flag`, `tool`, `resource`, `command`).
- Respostas ao usuário em português do Brasil.

## Especificação

O binário não lê nem edita specs: elas são Markdown puro, mantidas pelo
agente com as skills do framework. Projetos derivados criam dois tipos de
documento, que o esqueleto não traz prontos:

- `CLISPEC.md`, único, na raiz: a visão macro do binário (identidade,
  propósito, públicos, fora de escopo, superfície entregue e índice das
  specs). A skill `termfy-clispec` o escreve em entrevista com a pessoa.
- `specs/NNNN-slug.md`, um por evolução: status, mudanças de superfície,
  como o binário vai funcionar (`Behavior`), como o código deve ser feito
  (`Design`), tarefas e testes em checklist. A skill `termfy-spec` escreve
  cada spec em entrevista com a pessoa.

Antes de implementar qualquer command, screen ou tool, leia a spec aberta
que cobre o pedido; se nenhuma cobrir, rode a skill `termfy-spec` primeiro.
Siga o `Behavior` e o `Design` da spec, marque os itens da checklist ao
concluir cada entrega e, com tudo marcado, atualize a superfície e o índice
do `CLISPEC.md` e mude o status da spec para `done`.

## Ordem de leitura

1. Este arquivo.
2. `CLISPEC.md` e a spec aberta em `specs/`, quando existirem.
3. `docs/architecture.md` para entender as camadas.
4. A skill compatível com a tarefa em `.agents/skills/`. Quando a pessoa
   descrever a ferramenta em linguagem natural sem nomear uma skill, use
   `termfy`, a porta de entrada, que orquestra as demais na ordem do guia:
   - `termfy`: porta de entrada; conduz o ciclo inteiro;
   - `termfy-init`: personalizar este starter kit para um binário novo;
   - `termfy-brand`: nome, título, descrição, autor, links, créditos e paleta;
   - `termfy-clispec`: descrever o binário e manter o `CLISPEC.md`;
   - `termfy-spec`: escrever cada spec de evolução em `specs/`;
   - `termfy-database`: banco SQLite, só quando a pessoa pede armazenamento;
   - `termfy-api-import`: converter a documentação de uma API em spec;
   - `termfy-config`: settings, credenciais e variáveis;
   - `termfy-api`: client HTTP de serviço externo;
   - `termfy-cli`: commands, options, saída e exit codes;
   - `termfy-command-set`: família `recurso verbo` com tools e screen;
   - `termfy-mcp`: tools, resources e prompts;
   - `termfy-tui`: screens, tema e interação por teclado;
   - `termfy-web`: páginas, API e autenticação do modo web;
   - `termfy-test`: testes em todos os modos;
   - `termfy-review`: auditoria da entrega, sem editar;
   - `termfy-docs`: melhorar a documentação embutida em `docs/`;
   - `termfy-release`: versão, changelog, tag e release;
   - `termfy-mcp-client`: configuração nos clientes de agente.
   O arquivo `termfy.toml` declara `stack = "go"`: abra também o
   `references/go/guide.md` de cada skill que tiver um.
5. As `references/` indicadas pela skill. Citar uma referência não substitui
   abri-la.

## Regras que valem para toda mudança

- Todo arquivo de configuração próprio do starter kit ou de um binário
  derivado deve usar a sintaxe TOML e a extensão `.toml`. O arquivo de
  preferências `settings.json` é legado e migra sozinho para
  `settings.toml`, preservando as preferências já gravadas. Segredos ficam
  no cofre cifrado.
- Toda option, argument, subcommand, tool e key de configuração nasce
  documentada: `description` no registry, linha na tabela de `docs/` e,
  quando for conceito novo, parágrafo em prosa. O `--skill` imprime `docs/`
  inteiro mais a referência gerada do registry, então `docs/` precisa
  continuar correto para quem lê o binário sem o repositório.
- Exit codes vêm de `internal/app/exitcodes.go`. Zero é sucesso. Não invente
  números em commands; acrescente a família na tabela.
- Segredos nunca passam por argument, log, erro, `--json` sem `--reveal`,
  tool MCP ou frame da TUI. Leia com as funções do cofre em
  `internal/config`. A única exceção é o diálogo de segredo da TUI: uma
  senha gerada ou um token novo entra no frame só depois do `v` e sai da
  memória da tela ao fechar.
- Stdout recebe dados; stderr recebe progresso e avisos. Em `mcp`, stdout é
  do JSON-RPC.
- Um arquivo por command, por screen e por grupo de tools. Registro central
  em `internal/cli/commands/root.go`, `internal/tui/screens/registry.go` e
  `buildToolDefs` em `internal/mcpserver/server.go`.
- Cores da TUI só pelos slots ANSI e cores padrão do terminal.
- Documente código novo ou alterado com cabeçalho explicando o propósito do
  arquivo e comentário de documentação em funções exportadas, em inglês.
- Não edite `.agents/skills/termfy-*`. Mudança de skill acontece no
  framework; aqui ela chega pela manutenção conduzida por `termfy-init`.
- Os stubs de `template/` usam a build tag `termfytemplate` e ficam fora do
  binário. Depois de copiar um stub, remova a linha da tag do arquivo
  copiado.

## Validação antes de concluir

```bash
make validate
```

Encadeia formato, `go vet`, testes, o teste dos stubs, `docs-check`,
`skills-check`, `agents-check`, `opencli-check`, `web-check` e `build`. O painel web fica em `web/`. O build dele roda com `make web` e grava `internal/web/dist/`, que é versionado e embutido com `go:embed`. Depois de alterar `web/`, rode `make web`. O `make web-check` compara o hash das fontes com o build gravado e acusa um `dist/` desatualizado. Quem usa o template compila com `go build`, sem depender de runtime JavaScript. Quando o registry
de commands mudar, rode `make opencli` antes e revise o diff de
`docs/opencli.json`. Confira `git status --short` ao final e preserve
mudanças que já existiam.

`agents-check` confere o YAML das skills, links em `.claude/skills/`,
regras iguais em `CLAUDE.md` e `AGENTS.md`, limite de 24.000 bytes e
paridade dos servidores entre `.mcp.json`, `.codex/config.toml` e plugins
do Antigravity em `.agents/plugins/`. Configuração MCP é opcional; se
existir, mantenha os três clientes alinhados.

## Publicação

Toda alteração publicada sai com versão em `termfy.toml`, entrada em
`CHANGELOG.md`, tag `vX.Y.Z` e GitHub Release com binários. O fluxo está em
`docs/release.md`. Tags não são movidas.

## Status das tarefas no ClickUp

Após cada commit bem-sucedido, marque como `pronto` a tarefa ou subtarefa vinculada à entrega. Após o push bem-sucedido desse commit, marque-a como `publicado`. Registre repositório, SHA e destino do push na tarefa e confirme o status pelo ClickUpfy.

| Status | Quando usar |
| --- | --- |
| `nao iniciado` | Demanda registrada que ainda não foi priorizada. |
| `triagem` | Esclareça o pedido, confira duplicidades e identifique o responsável. |
| `proxima etapa` | Trabalho priorizado que já tem próxima ação e condição de aceite. |
| `em andamento` | Há alguém executando a tarefa, com plano e cronômetro. |
| `refazer` | A revisão pediu ajustes. Registre o que corrigir e retome em `em andamento` ao começar. |
| `revisar` | A entrega está disponível e validada para revisão. Registre como conferi-la. |
| `pronto` | O commit da entrega foi criado. Registre o repositório e o SHA. |
| `publicado` | O push do commit foi confirmado. Registre remoto, branch e versão ou release quando aplicável. |
| `concluido` | Encerramento por orientação do usuário após conferir a entrega em produção ou o aceite da entrega interna. |
