# Docker

O kit distribui o binário também em container: a imagem tem um estágio
só, o executável estático embutindo o painel web, e roda o modo web. Os
dados (`settings.toml`, cofre e usuários) ficam num volume, na pasta
apontada por `TERMFY_HOME` (`/data`).

## Só o binário

```bash
make docker-build              # docker build -t termfy:local .
docker run -d --name termfy -p 127.0.0.1:8080:8080 -v termfy-data:/data termfy:local
curl http://127.0.0.1:8080/healthz
```

O painel abre em `http://127.0.0.1:8080`. Na primeira subida, o código de
setup aparece no log (`docker logs termfy`); quem preferir cria o usuário
pelo CLI:

```bash
docker exec termfy /termfy server user set admin --generate
```

Os outros modos funcionam na mesma imagem, trocando o comando:

```bash
docker exec -it termfy /termfy            # TUI
docker exec termfy /termfy about --json   # CLI
docker run -i --rm -v termfy-data:/data termfy:local mcp   # MCP via stdio
```

## Com Cloudflare Tunnel

O `docker-compose.yml` da raiz sobe dois serviços na mesma rede: o
binário e o `cloudflared`. Nenhuma porta fica pública no host; o painel
local responde só em `127.0.0.1:8080` e a internet chega pelo tunnel.

1. No Cloudflare Zero Trust, crie um tunnel e, na rota do hostname
   público, aponte o serviço para `http://termfy:8080` (o nome do serviço
   do binário no compose).
2. Grave o token do tunnel num arquivo `.env` ao lado do compose, sem
   versionar esse arquivo:

   ```bash
   echo "CLOUDFLARE_TUNNEL_TOKEN=<token do tunnel>" > .env
   ```

3. Suba a stack:

   ```bash
   docker compose up -d --build
   ```

4. Diga ao binário qual é o endereço público e que ele está atrás do
   proxy. Sem isso, o login pelo hostname falha na checagem de origem:

   ```bash
   docker compose exec termfy /termfy config set server.public_url https://<hostname>
   docker compose exec termfy /termfy config set server.trust_proxy true
   docker compose restart termfy
   ```

5. Abra `https://<hostname>`, crie o primeiro usuário com o código de
   setup do log (`docker compose logs termfy`) e entre. O mesmo endereço
   serve o MCP em `https://<hostname>/mcp`, para o ChatGPT e o claude.ai.

## Atualizar

```bash
docker compose build termfy
docker compose up -d
```

O volume `termfy-data` guarda `settings.toml`, o cofre de credenciais e
os usuários entre uma versão e outra. `docker compose down` para a stack
sem apagar os dados; `docker compose down -v` apaga também o volume.

Num projeto criado a partir do template, o `tools/init` renomeia a imagem,
o serviço, o volume e a variável `TERMFY_HOME` junto com o binário.
