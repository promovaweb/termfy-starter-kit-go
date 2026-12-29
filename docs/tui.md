# TUI

A interface de terminal abre com `{{bin}}` sem argumentos ou com
`{{bin}} tui`. Ela exige stdin e stdout em um TTY; fora disso o processo
encerra com exit code 8. A TUI roda sobre o Bubble Tea v2, com Lip Gloss v2
para o estilo, Bubbles v2 para os spinners e Glamour v2 para o Markdown da
aba Docs. O código fica em `internal/tui/`, e cada aba em um arquivo de
`internal/tui/screens/`.

## Abas

| Aba | Ícone | Conteúdo |
| --- | --- | --- |
| Overview | `overview` | Environment (binary e platform), State (settings, cofre e master key) e Next steps com os comandos de terminal, a configuração MCP e os botões de copiar e recarregar. |
| Settings | `settings` | Tabela com key, valor e padrão de cada setting, com painel de detalhe. `Enter` ou `e` edita, `x` volta ao padrão. |
| Credentials | `vault` | Nomes das credenciais do cofre, origem da master key, total e arquivo do cofre. Valores não aparecem. `a` cria, `Enter` ou `e` troca o valor, `d` remove. |
| Docs | `docs` | Índice dos tópicos da documentação embutida e o documento em Markdown, com rolagem. `t` escolhe o tópico. |
| About | `about` | Binary, Project, Credits e, no layout largo, Standards. `c` copia o link do projeto. |
| Server | `link` | Modo web: endereço, estado do servidor, URL do MCP, contagens de acesso e como conectar o ChatGPT e o claude.ai. `u` edita a URL pública, `c` copia a URL do MCP, `r` confere de novo e `a` abre a aba Access. |
| Access | `user` | Quem acessa o modo web: usuários, tokens de API e conexões OAuth, com criação, troca de senha, rotação, revogação e desconexão. Detalhes na seção [Aba Access](#aba-access). |

A primeira linha reúne o nome, a versão e a distribuição Linux (de
`/etc/os-release`) ou o nome do sistema operacional. Abaixo dela, o Menu
mostra as abas dentro de uma borda, cada uma com a tecla numérica, o ícone e
o nome, como ` 1 ⌂ Overview ` e ` 2 ⚙ Settings `. A aba ativa aparece em
negrito sobre o fundo de destaque. Quando os rótulos com ícone não cabem, as
abas mostram só número e nome; quando nem isso cabe, as inativas mostram só
o número.

O clique abre a aba e a roda do mouse sobre o Menu troca de aba. A aba
inicial vem de `tui.initialTab` em settings.toml ou de `--tab`, com os
valores `overview`, `settings`, `credentials`, `docs`, `about`, `server` e
`access`.

## Teclas

`Tab` percorre menu, controles do conteúdo e rodapé em ordem visual, com
foco visível, e volta ao início depois do último. `Shift+Tab` faz o caminho
inverso. `Enter` ativa o controle em foco. Um diálogo aberto mantém o
percurso dentro dele e devolve o foco ao controle de origem ao fechar.

Cada atalho visível aparece na linha do rótulo, em negrito e com contraste
invertido (`ShortcutBadge`), nas abas, no rodapé, nos botões, na ajuda, na
paleta e nos diálogos. Exemplos: `1 Overview`, `r reload` e `Esc Cancel`.

| Tecla | Ação |
| --- | --- |
| `←` `→` `[` `]` | aba anterior ou seguinte |
| `Tab` `Shift+Tab` | próximo controle ou controle anterior |
| `1` … `9` | ir para a aba de mesmo número |
| `Ctrl+K` `:` | abrir a paleta de comandos |
| `?` | mostrar ou esconder a ajuda |
| `Esc` | fechar o diálogo, a paleta ou a ajuda; sem nada aberto, sair |
| `q` `Ctrl+C` | sair; `Ctrl+C` sai mesmo com um diálogo aberto |

Dentro de um campo de texto, letras e números vão para o campo. Cada screen
declara os próprios comandos em `Actions()`. O shell executa a ação pela
tecla, mostra na barra inferior, lista na ajuda e na paleta e executa no
clique. As ações da tela vêm antes das globais. Uma ação com `Hidden: true`
fica fora da barra e continua na ajuda e na paleta.

## Paleta de comandos

`Ctrl+K` ou `:` abre a paleta. Ela lista as ações da aba, as entradas
`Go to <aba>`, as ações das outras abas (troca a aba e executa),
`Reload this screen`, a ajuda e a saída. A busca aceita as letras em
sequência, sem exigir a palavra inteira: `gtab` acha `Go to About`. `↑` `↓`
e `j` `k` movem, `PgUp` `PgDn` e `Home` `End` pulam, `Enter` executa e
`Esc` fecha. A linha responde ao clique. O item `^K commands`, no canto
direito da barra, também abre a paleta.

## Barra de status e toasts

A barra inferior tem três áreas: o resumo da tela à esquerda
(`ctx.Status`), as ações da tela no meio e `^K commands` à direita. No
layout compacto ficam só `? help` e `q quit` no meio. O clique num item da
barra executa a ação. O resumo usa o espaço que sobra depois de reservar
`? help`, `q quit` e `^K commands`; as ações da tela entram só quando cabem
inteiras.

`ctx.Notify(mensagem, tom)` mostra um toast no canto inferior direito. No
máximo três ficam visíveis e o mais antigo fecha primeiro. Cada toast some
em 4 segundos ou com um clique. Os tons são `ToneInfo`, `ToneOK`,
`ToneWarn` e `ToneError`.

## Diálogos

O shell desenha os diálogos. A tela pede o valor e recebe a resposta numa
função, chamada dentro do `Update` do Bubble Tea:

```go
ctx.Prompt(tui.PromptOptions{Title: "Add credential", Label: "Name"}, func(name string, ok bool) {
    if !ok {
        return
    }
    ctx.Confirm(tui.ConfirmOptions{Title: "Remove", Message: "Remove " + name + "?", Danger: true}, func(yes bool) {
        // ...
    })
})
ctx.Choose(tui.ChooseOptions{Title: "Icons", Items: []string{"unicode", "ascii"}}, func(i int, ok bool) {})
ctx.Secret(tui.SecretOptions{Title: "Token ci", Message: "API token for CI.", Value: token}, func() {})
```

| Diálogo | Campos | Interação |
| --- | --- | --- |
| `Confirm` | `Title`, `Message`, `ConfirmLabel`, `Danger` | `Enter` no botão em foco, `y` e `n`, `←` `→` e `Tab` entre botões, `Esc` cancela |
| `Prompt` | `Title`, `Label`, `Initial`, `Placeholder`, `Secret`, `Validate` | digitação, paste, `Backspace`, `Delete`, `Ctrl+U` limpa, `←` `→` `Home` `End`, `Enter` envia por `Validate`, `Esc` cancela |
| `Choose` | `Title`, `Items`, `Initial` | `↑` `↓`, `j` `k`, `PgUp` `PgDn`, `Home` `End`, `Enter`, `Esc` |
| `Secret` | `Title`, `Message`, `Value` | `c` copia, `v` mostra ou esconde, `Esc` fecha; `Tab`, `Shift+Tab` e `←` `→` entre botões e `Enter` no botão em foco |

`Confirm` responde `true` ao aceitar e `false` ao cancelar. `Prompt`
responde o texto e `ok` falso no `Esc`. `Choose` responde o índice. `Danger`
pinta o botão com a cor de erro. `Prompt` com `Secret` mostra bolinhas e o
valor não chega ao frame. `Validate` devolve uma mensagem para manter o
diálogo aberto, mostrada abaixo do campo. Um clique fora do diálogo cancela.

`Secret` entrega um valor que a pessoa precisa guardar uma única vez, como
uma senha gerada ou um token novo. O valor começa escondido e o diálogo
avisa que ele não aparece de novo. Ele só entra no frame depois do `v` e
sai da memória do diálogo ao fechar, por `Esc`, pelo botão ou por um clique
fora. `c` envia o valor ao terminal por OSC 52. Como o OSC 52 não confirma
a gravação, o toast diz que o texto foi enviado e pede para colar e
conferir. É a única exceção à regra de que segredo nunca chega a um frame.

## Aba Server

A aba Server resume o modo web sem exigir que o servidor esteja no ar. Ela
lê `settings.toml` e o cofre e testa `/healthz` em segundo plano via
`ctx.Async`, com spinner visível enquanto consulta, sem travar o teclado.

O cartão Server mostra estado (`running` com versão ou `stopped`), endereço
de escuta (`host:port`), URL do painel web (a partir de 30 linhas de altura)
e URL do MCP. O cartão Access mostra contagens de usuários, tokens de API e
clientes OAuth conectados, com botão para abrir a aba Access. O cartão
Connect traz os passos para ligar ChatGPT e claude.ai.

Ações disponíveis por tecla, barra inferior, paleta e botões: `u` edita
`server.public_url`, `c` copia a URL do MCP (OSC 52), `a` abre a aba Access
e `r` confere `/healthz` de novo.

## Aba Access

A aba Access, logo depois de Server, gerencia quem chega ao modo web sem
sair do terminal. Ela lê o cofre e funciona com o servidor parado. Três
painéis:

| Painel | Colunas | Ações |
| --- | --- | --- |
| Users | usuário, criação e último login | `a` cria, `p` troca a senha, `d` remove |
| API tokens | nome, prefixo, scopes, validade e último uso | `a` cria, `o` rotaciona, `d` revoga |
| Connections | cliente, estado, scopes e último uso | `d` desconecta |

`a` e `d` valem para o painel em foco. `p` age sempre no usuário
selecionado e `o` no token selecionado. `u`, `t` e `c` levam o foco para
Users, API tokens e Connections. `↑` `↓` `j` `k` andam na lista em foco e
`r` recarrega. `Tab` e `Shift+Tab` percorrem os seletores de painel, as
linhas e os botões; no modo de duas faixas, o painel do controle em foco
passa a ser o painel das ações e ganha a borda de destaque. Cada botão roda
a mesma função da tecla.

Criar usuário e trocar senha perguntam primeiro como definir a senha: gerar
uma senha forte (primeira opção) ou digitar. A senha digitada é pedida duas
vezes, com `Secret: true`, e precisa de pelo menos 10 caracteres. Senhas
diferentes mantêm o diálogo aberto e não gravam nada. O hash argon2id e
toda gravação no cofre rodam em `ctx.Do`, com spinner e texto de
progresso visíveis sem travar o teclado. A senha gerada aparece uma única
vez no diálogo `Secret`.

O token novo recebe nome, scopes (`read` e `write`, só `read` ou `admin`) e
validade: sem vencimento, 30, 90 ou 365 dias. Rotacionar gera um valor e um
id novos, mantém nome e scopes e invalida o valor antigo na mesma gravação.
O valor do token novo ou rotacionado aparece só no diálogo `Secret`; os
painéis mostram apenas o prefixo.

Remover, revogar, rotacionar e desconectar pedem confirmação. Remover o
último usuário avisa que o servidor volta ao primeiro acesso: `{{bin}} serve`
imprime um código de setup e o painel web pede um usuário novo. Se o usuário
virou o último com o diálogo aberto, a aba pede uma segunda confirmação com
esse aviso. Uma ação confirmada vale para o item que o diálogo mostrou,
mesmo que a lista mude enquanto ele está aberto. `Esc` em qualquer diálogo
cancela sem gravar.

Com 80 colunas ou mais e 30 linhas ou mais, Users e Connections dividem a
faixa de cima e API tokens ocupa a de baixo. Em terminais menores, uma linha
de seletores (`u Users`, `t API tokens`, `c Connections`, com as contagens)
fica acima de um painel por vez. `Enter` ou clique num seletor mostra o
painel dele, e `Tab` segue para as linhas e os botões do painel visível.
Cada painel vazio diz o que fazer.

## Mouse

Com `tui.mouse` em `true`, o padrão, o clique numa aba abre a aba; numa
linha de tabela ou de lista, o primeiro clique seleciona e o segundo ativa;
num botão, num item da barra, numa linha da paleta ou da ajuda e num botão
de diálogo, o clique executa a mesma função da tecla. O clique no cabeçalho
de uma tabela ordena a coluna. A roda rola listas e documentos e troca de
aba sobre o Menu. O item sob o ponteiro recebe destaque e o ponteiro vira
mão (OSC 22) onde o terminal aceita.

Com o mouse ligado, a maioria dos terminais deixa de selecionar texto por
arrastar. Use `Shift` e arraste para selecionar. Com `tui.mouse` em `false`,
o terminal volta a selecionar com o mouse e a TUI fica só com o teclado.

## Layout responsivo

`ctx.Layout()` devolve três faixas, medidas em colunas: `LayoutWide` a
partir de 120, `LayoutMedium` a partir de 80 e `LayoutCompact` abaixo de
80. O shell chama `Mount` de novo a cada mudança de tamanho, então a tela
precisa funcionar nas três faixas. Em `wide` os painéis ficam lado a lado.
Em `medium` o painel secundário continua ao lado, mais estreito. Em
`compact` a tela empilha numa coluna e esconde o conteúdo secundário.

Abaixo de 60×16 o shell troca a tela inteira pela mensagem
`Terminal too small: W×H, needs 60×16.`, com `q` para sair, até o terminal
crescer. A screen não repete essa mensagem.

Os espaçamentos vêm de `ctx.Space()` (`internal/tui/spacing.go`). Em
`medium` e `wide`, as margens laterais têm três colunas, os cartões têm
padding de duas colunas e uma linha e uma linha vazia separa o Menu, o
conteúdo e a barra, a partir de 20 linhas de altura. Em `compact`, as
margens e o padding lateral têm uma coluna, sem padding vertical nem linhas
de separação. Os botões usam `c copy MCP config`, com dois espaços entre
controles. Diálogos e toasts têm padding de duas colunas e uma linha.

Todo texto fica dentro do painel. O título vai na borda de cima, no
formato `╭─ Título ─╮`, e o conteúdo maior que o cartão rola num
`ScrollPanel`, com o polegar `┃` desenhado sobre a borda direita só quando
há conteúdo excedente.

## Arquivos e pausa

`Screen.Watch()` devolve os arquivos que a tela lê. O shell confere tamanho
e data de cada um a cada segundo. Quando outro processo muda um deles, a
tela recarrega e o toast `Updated from disk` aparece. Uma gravação feita
pela própria tela não dispara o aviso, porque o recarregamento grava a nova
referência. Overview, Settings, Credentials, Server e Access observam settings.toml,
credentials.json e master.key.

Quando a janela do terminal perde o foco, o shell chama `OnPause`; ao
recuperar, chama `OnResume`. Pare timers e animações em `OnPause`. O título
da janela mostra `<título> · <aba>`.

A setting `tui.motion` (boolean, padrão `true`) liga as animações curtas de
diálogos, toasts e spinners. Com `false`, a interface fica estática.

## Trabalho lento e respostas atrasadas

Nada lento roda no `Update`. Leitura de arquivo, cofre e documentação passa
por `ctx.Async(func() any { ... })`: a função roda fora do laço de eventos
e o valor devolvido chega ao `Update(ctx, msg)` da mesma tela. Cada tela tem
um contador de geração, que avança quando ela abre, fecha ou recarrega. Uma
resposta de uma geração antiga é descartada, então a resposta de uma tela
que já fechou nunca altera a tela atual.

Gravação usa `ctx.Do(func() any { ... })`. A resposta sempre chega à tela que
pediu, mesmo que ela tenha sido fechada ou recarregada no meio. Sem isso, um
token recém-criado, que aparece uma única vez, poderia se perder.

## Ícones

`internal/tui/icons.go` guarda três conjuntos com os mesmos nomes de papel:
`nerd` (Nerd Font), `unicode` e `ascii`. Os papéis seguem o significado
(`IconOverview`, `IconSettings`, `IconVault`, `IconCopy`, `IconRefresh`,
`IconOK` e outros), não o desenho.

`tui.icons` escolhe o conjunto. `auto` (padrão) usa `nerd` no Ghostty, no
Kitty, no WezTerm e no Omarchy (`OMARCHY_PATH` ou a pasta
`~/.local/share/omarchy`), `ascii` no console Linux (`TERM=linux` ou
`dumb`) e `unicode` nos demais. No conjunto `ascii`, as bordas também
passam a `+`, `-` e `|`.

A screen lê os ícones de `ctx.Icons()` e monta o rótulo com `tui.WithIcon`.
Nenhum glifo fixo fica no código da screen.

## Tema

Toda cor da TUI vem da paleta do terminal: os 16 slots ANSI ou o texto e o
fundo padrão. Nenhum RGB aparece no código. O terminal pinta com o tema
dele, então trocar o tema do terminal muda a TUI na hora, e a transparência
e o blur do fundo continuam.

Ao abrir, a TUI pergunta a paleta ao terminal (OSC 4 dos 16 slots, OSC 10 e
OSC 11) e espera até 300 ms antes do primeiro quadro. Com resposta, ela
escolhe qual slot ocupa cada papel: texto apagado legível sobre o fundo
(alguns temas, como o Solarized Dark, pintam o preto brilhante igual ao
fundo), acento com contraste (entre a cor normal e a brilhante) e o texto
da barra. Sem resposta, usa o mapeamento padrão. A escolha vale até a
próxima abertura.

| Papel | Slot |
| --- | --- |
| `Background`, `Surface`, `SurfaceHigh`, `BarBackground` | fundo padrão do terminal |
| `Text`, `TextStrong`, `KeyText` | texto padrão do terminal |
| `TextDim`, `Border`, `BarText` | ANSI 8 (preto brilhante) |
| `Accent`, `BorderActive`, `KeyBackground` | ANSI 4 (azul) |
| `AccentSecondary` | ANSI 5 (magenta) |
| `OK` | ANSI 2 (verde) |
| `Warn` | ANSI 3 (amarelo) |
| `Error` | ANSI 1 (vermelho) |

O acento do binário fica em `DefaultTerminalSlots`
(`internal/tui/theme.go`), sempre como slot ANSI (`Accent: tui.ANSICyan`,
por exemplo). Para testar a escolha dos slots, passe uma paleta conhecida a
`tui.TerminalTheme(&colors)`, como faz `TestThemesFromTerminalPalette`.

O Markdown da aba Docs usa um estilo do Glamour montado a partir do tema,
com os números dos slots, sem realce de código. O texto ANSI que o Glamour
devolve é lido de volta e qualquer cor fora dos 16 slots cai para a cor
base.

## Componentes

`internal/tui/components.go` guarda os componentes compartilhados. Todos
desenham numa `Canvas` de células e recebem o `*Context` da tela.

| Componente | Uso |
| --- | --- |
| `Panel` | Cartão com título na borda arredondada; `Active` destaca o painel em foco. Devolve a área interna. |
| `ScrollPanel` | Cartão com rolagem por teclado (`ScrollBy`, `ScrollTo`, `Page`) e roda; o polegar aparece só com conteúdo excedente. |
| `KeyValueTable` | Rótulo apagado e valor alinhados, com cor opcional por linha (`KVRow.Colored`). |
| `Table` | Cabeçalho em caixa alta que ordena no clique, seleção com `›`, linha clicável, teclado, roda e texto próprio para a tabela vazia. |
| `List` e `ListPanel` | Lista com rolagem, seleção e clique na linha. |
| `StateView` | Bloco de `StateLoading`, `StateEmpty` ou `StateError`, com título, texto e um botão opcional. |
| `Spinner` | Quadro atual do spinner do Bubbles, animado só com `tui.motion`. |
| `ProgressBar` | Barra de 0 a 1 com rótulo. |
| `Link` e `LinkZone` | Hyperlink OSC 8; o clique copia a URL por OSC 52. |
| `Button` e `Buttons` | Atalho e rótulo clicáveis, com parada de foco, ligados à mesma função da ação. |
| `ShortcutBadge` | Tecla em negrito com contraste invertido. |
| `Heading`, `Dim`, `Bullets`, `Split` | Texto, listas e divisão vertical da altura. |

## Como criar uma screen

1. Crie `internal/tui/screens/<id>.go` com um tipo que embute
   `tui.BaseScreen` e implementa `ID`, `Title`, `Icon`, `Description`,
   `Mount`, `Render` e, quando recebe respostas, `Update`.
2. Em `Mount(ctx)`, dispare as leituras com `ctx.Async`. Em `Render(ctx, c,
   area)`, leia `ctx.Layout()` e componha para as três faixas.
3. Declare os comandos em `Actions()`. Cada entrada tem `Keys`,
   `Description`, `Icon` e `Run`.

   ```go
   func (s *Orders) Actions() []tui.Action {
       reload := func(ctx *tui.Context) {
           ctx.Refresh()
           ctx.Notify("Reloaded", tui.ToneOK)
       }
       return []tui.Action{
           {Keys: []string{"r"}, Description: "reload", Icon: tui.IconRefresh, Run: reload},
       }
   }
   ```

4. Use `Table` para a coleção e `KeyValueTable` no detalhe. Ligue o clique
   à mesma função da ação, com `Button` ou com a ativação da linha.
5. Use `ctx.Status` para o resumo da barra e `ctx.Notify` para o resultado
   de cada ação. Pergunte com `ctx.Confirm`, `ctx.Prompt` e `ctx.Choose`;
   entregue um valor de uso único com `ctx.Secret`.
6. Declare `Watch()` para os arquivos que a tela lê. Inicie trabalho em
   `OnEnter`, pare em `OnLeave` e em `OnPause`, retome em `OnResume`.
7. Registre em `screens.All` (`internal/tui/screens/registry.go`) e em
   `screens.IDs`. A ordem da lista é a ordem das abas. A lógica de dados
   vem das mesmas funções do CLI (`internal/config`, `internal/skill`).
8. Se o `id` for uma aba inicial válida, ele já entra em `--tab` por
   `screens.IDs`; acrescente-o também aos valores de `tui.initialTab` no
   schema de settings (`internal/config/settings.go`).

Toda saída devolve o terminal ao estado normal: tela alternativa, mouse e
modo do teclado são desligados pelo Bubble Tea para `q`, `Esc`, `Ctrl+C` e
para um SIGINT vindo de fora, que sai com exit code 130.

## Testar sem terminal

`internal/tui/harness_test.go` dirige o model por mensagens, sem terminal:
monta `tui.NewModel` com `Manual: true`, roda cada comando devolvido pelo
`Update` e devolve a mensagem ao model, e lê o quadro com
`m.Draw().PlainLines()`. Os timers (toasts, animações, espera da paleta,
observação de arquivos) só disparam por `m.FireTimers()`.

`internal/tui/shell_test.go` guarda os quadros de cada aba em 60×16, 80×24,
120×32 e 200×60 em `internal/tui/testdata/frames/`. Os arquivos só são
regravados com a flag `-update`:

```bash
go test ./internal/tui -run TestReferenceFrames -update
```

Os testes também conferem a largura exata de cada linha, o foco nos dois
sentidos, cada diálogo aceito e cancelado, a paleta, o clique igual à
tecla, paletas claras e escuras sem cor fora dos slots, a resposta atrasada
descartada, as teclas de saída e a ausência do segredo nos quadros. No
diálogo `Secret`, o valor aparece só depois do `v`.
