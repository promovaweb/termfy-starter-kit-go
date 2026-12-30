# Termfy Starter Kit (Go) as a container: one static binary, the embedded
# web panel and a data volume. Build with `docker build -t termfy:local .`
# or `make docker-build`; run the full stack (binary + Cloudflare Tunnel)
# with `docker compose up -d`. See docs/docker.md.

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/termfy . \
    && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/termfy /termfy
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV TERMFY_HOME=/data HOME=/data
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/termfy"]
CMD ["serve", "--host", "0.0.0.0", "--port", "8080"]
