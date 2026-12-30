# Release

Toda alteração publicada sai com versão, changelog, tag e GitHub Release.

1. Atualize `version` em `termfy.toml` (SemVer).
2. Registre a mudança em `CHANGELOG.md`, no formato Keep a Changelog.
3. Rode `make validate`.
4. Commit: `release: <bin> vX.Y.Z`.
5. Tag: `git tag vX.Y.Z`.
6. Push da `main` e só desta tag: `git push origin main vX.Y.Z`. Tags de
   outras entregas ficam fora.
7. O workflow `release.yml` valida o projeto, extrai as notas da seção da
   versão no `CHANGELOG.md` e roda o GoReleaser 2.20.7, que compila os
   binários, gera o `SHA256SUMS` e publica a GitHub Release com essas
   notas.
8. Confira a release em `https://github.com/<org>/<repo>/releases/tag/vX.Y.Z`.

Uma tag publicada nunca é movida. Correção posterior recebe nova versão.

Os binários seguem o nome `<bin>-<sistema>-<arquitetura>`, iguais aos do kit
em Bun: `linux` e `darwin` em `x64` e `arm64`, e `windows` em `x64`
(sem `windows-arm64`). Eles saem sem compactação, com `CGO_ENABLED=0`, e o
arquivo `SHA256SUMS` traz o hash de cada um. A configuração fica em
`.goreleaser.yaml`.

## Container

Quando o projeto tem `Dockerfile`, a imagem faz parte da publicação:
construa a partir do commit da release, marque com a versão
(`docker build -t <bin>:X.Y.Z .`), confira `docker run --rm <bin>:X.Y.Z
--version` e o `/healthz` do `serve`, conforme a skill `termfy-release`.
O `docker-compose.yml` com o Cloudflare Tunnel está em `docs/docker.md`.

## Build local

```bash
make build          # dist/<bin> para a plataforma atual
make build-all      # dist/<bin>-<plataforma> para todas
goreleaser check    # confere a .goreleaser.yaml
goreleaser release --snapshot --clean   # release local, sem publicar
./dist/<bin> --version
```

O CI confere a configuração com `goreleaser check` na versão 2.20.7,
a mesma do workflow de release.
