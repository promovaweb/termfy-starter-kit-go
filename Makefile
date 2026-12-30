BIN ?= termfy

.PHONY: dev test test-template vet fmt validate build build-all opencli opencli-check docs-check skills-check agents-check skills-install skills-update init web web-check docker-build docker-up docker-down

dev:
	go run . $(ARGS)

test:
	go test ./...

test-template:
	go test -tags termfytemplate ./template/...

vet:
	go vet ./...

fmt:
	@test -z "$$(command gofmt -l .)" || { command gofmt -l .; exit 1; }

opencli:
	go run . --opencli > docs/opencli.json

opencli-check:
	go run ./tools/checkopencli

docs-check:
	go run ./tools/checkdocs

skills-check:
	go run ./tools/checkskills

agents-check:
	go run ./tools/checkagents

docker-build:
	docker build -t $(BIN):local .

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

web:
	cd web && bun install --frozen-lockfile && bun run build

web-check:
	go run ./tools/checkweb

validate: fmt vet test test-template docs-check skills-check agents-check opencli-check web-check build

build:
	mkdir -p dist
	CGO_ENABLED=0 go build -o dist/$(BIN) .

build-all:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/$(BIN)-linux-x64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o dist/$(BIN)-linux-arm64 .
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -o dist/$(BIN)-darwin-x64 .
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o dist/$(BIN)-darwin-arm64 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/$(BIN)-windows-x64.exe .

skills-install:
	npx -y skills add https://github.com/promovaweb/termfy -y -a universal -a claude-code -a codex -a antigravity-cli -a opencode -a cursor -a gemini-cli

skills-update:
	npx -y skills update -y -p

init:
	go run ./tools/init $(ARGS)
