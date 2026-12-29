# Modo web: administração do acesso

Esta etapa entrega a camada de autenticação e os commands de administração. O servidor HTTP, o app no navegador e os commands `serve`, `server status` e `server connect` chegam em etapa posterior. Nada aqui abre porta.

Usuários, tokens de API, clientes OAuth e concessões ficam no mesmo cofre cifrado das credenciais (`~/.{{bin}}/credentials.json`). Cada coleção ocupa uma entrada reservada com o prefixo `@auth/`. O command `credentials list` não mostra essas entradas.

| Entrada | Conteúdo |
| --- | --- |
| `@auth/users` | usuários com hash de senha em argon2id |
| `@auth/tokens` | tokens de API com hash SHA-256 |
| `@auth/oauth-clients` | clientes OAuth registrados ou vistos por documento |
| `@auth/oauth-grants` | concessões com hashes de access e refresh tokens |
| `@auth/keys` | chave de assinatura das sessões |

O formato é o mesmo do kit em Bun. Um usuário criado em um kit entra no outro. Um token criado em um kit vale no outro.

## Usuários

```bash
{{bin}} server user set admin
{{bin}} server user set admin --generate
printf '%s' "$SENHA" | {{bin}} server user set admin --stdin
{{bin}} server user list
{{bin}} server user remove alice
```

A senha nunca passa por argumento. Ela é digitada sem eco, lida da primeira linha do stdin ou gerada com 24 caracteres sem ambiguidade. A senha gerada aparece uma vez. A senha precisa de dez caracteres ou mais e fica gravada com argon2id. A sessão do navegador dura 12 horas em cookie assinado. Trocar a senha encerra as sessões abertas daquele usuário. Remover o usuário encerra também as conexões OAuth que ele autorizou.

Enquanto não existe usuário, a camada guarda um código de setup de dez caracteres. O código vale uma vez e só naquele processo. Quem cria o primeiro usuário prova acesso ao terminal da máquina.

## Tokens de API

```bash
{{bin}} server token create n8n
{{bin}} server token create ci --scope read --expires 90
{{bin}} server token list
{{bin}} server token rotate tok_0123456789
{{bin}} server token revoke tok_0123456789
```

O valor tem o prefixo do binário seguido de 32 caracteres. Ele aparece uma vez, na criação ou na rotação. O cofre guarda só o SHA-256. A rotação troca o id e invalida o valor antigo na mesma gravação. Sem `--expires`, a rotação mantém a regra de validade original. Com `--expires <days>`, ela grava a nova validade.

| Escopo | Permite |
| --- | --- |
| `read` | consultas e tools que só leem |
| `write` | tools que criam, alteram ou apagam |
| `admin` | settings, credenciais, tokens e clientes OAuth |

## Clientes OAuth

```bash
{{bin}} server oauth list
{{bin}} server oauth revoke client_abc123
```

O servidor OAuth 2.1 fica na camada de autenticação como funções testáveis, sem abrir porta. Ele publica os documentos de descoberta, registra clientes, autoriza com PKCE S256, troca e renova códigos com rotação, revoga tokens e lê o documento de metadados do cliente por URL com proteção contra rede interna.

| Peça | Padrão |
| --- | --- |
| Descoberta | RFC 9728 e RFC 8414, com o alias OpenID |
| Registro do cliente | RFC 7591 ou documento de metadados do cliente |
| Autorização | PKCE S256 obrigatório e `resource` igual à URL de `/mcp` |
| Tokens | access token de 1 hora e refresh token rotativo de 30 dias |
| Revogação | revoga refresh e access tokens da concessão |

Todo cliente é público. A segurança vem do PKCE, da URI de retorno conferida por igualdade e do consentimento. O código de autorização vale 60 segundos e uma vez. Um refresh token já usado que volte revoga a conexão inteira. O OAuth concede `read` e `write`. Ele nunca concede `admin`.

## Redefinir a autenticação

```bash
{{bin}} server reset-auth --yes
```

O command apaga usuários, tokens e conexões OAuth. As credenciais comuns ficam. Sem `--yes`, ele pede confirmação no terminal.

## Segurança

Só o hash fica gravado. Senha, token e refresh token nunca aparecem em listagem, log ou erro. A comparação de segredos usa tempo constante. O limite de tentativas protege login, setup, registro OAuth e endpoint de token. O documento de metadados do cliente recusa host interno, não segue redirect, expira em 5 segundos e aceita no máximo 5 KiB.
