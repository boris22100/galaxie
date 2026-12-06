FROM --platform=$BUILDPLATFORM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go-builder
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download && go mod verify
COPY server/ ./
COPY --from=web-builder /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags="-s -w -X [github.com/boris22100/galaxie/internal/version.Version=$](https://github.com/boris22100/galaxie/internal/version.Version=$){VERSION}" -o /galaxie ./cmd/galaxie

FROM alpine:latest
RUN apk upgrade --no-cache \
    && apk add --no-cache ffmpeg ca-certificates tzdata \
    && adduser -D -u 1000 galaxie \
    && mkdir -p /app /data /music \
    && chown -R galaxie:galaxie /app /data /music

WORKDIR /app
COPY --from=go-builder /galaxie /app/galaxie
USER galaxie

EXPOSE 8010
ENTRYPOINT ["/app/galaxie"]
