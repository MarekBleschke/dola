FROM node:24.22.2-bookworm-slim AS web
# The same layout as the repository, so package.json's path to the UI library resolves.
WORKDIR /src/apps/ziva/web
COPY --from=packages ui/package.json /src/packages/ui/
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY --from=packages ui/src/ /src/packages/ui/src/
COPY web/ ./
ARG VERSION=dev
RUN ZIVA_VERSION="${VERSION}" npm run build

FROM golang:1.26.5-bookworm AS build
# The same layout as the repository, so go.mod's replace directives resolve.
WORKDIR /src/apps/ziva
COPY --from=packages backend/go.mod backend/go.sum /src/packages/backend/
COPY --from=packages database/go.mod database/go.sum /src/packages/database/
COPY go.mod go.sum ./
RUN go mod download
COPY --from=packages backend/ /src/packages/backend/
COPY --from=packages database/ /src/packages/database/
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY migrations/ ./migrations/
COPY web/embed.go ./web/embed.go
COPY --from=web /src/apps/ziva/web/dist/ ./web/dist/
ARG VERSION=dev
# The cache mount keeps compiled packages between builds, so only what changed compiles again.
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath \
    -ldflags "-X github.com/MarekBleschke/dola/apps/ziva/internal/command.version=${VERSION}" \
    -o /out/ziva ./cmd/ziva

FROM debian:bookworm-slim AS runtime
RUN groupadd --gid 10001 ziva \
    && useradd --uid 10001 --gid ziva --no-create-home ziva \
    && install -d -o ziva -g ziva -m 0700 /data
COPY --from=build /out/ziva /usr/local/bin/ziva
USER 10001:10001
ENV ZIVA_ADDR=0.0.0.0:8580 ZIVA_DB=/data/ziva.db ZIVA_LOCALE=C
EXPOSE 8580
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/ziva"]
