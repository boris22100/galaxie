FROM --platform=$BUILDPLATFORM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json ./
RUN npm install
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go-builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src/server
COPY server/ ./
COPY --from=web-builder /src/web/dist ./web/dist
RUN go get golang.org/x/sys@latest && go mod tidy
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags="-s -w" -o /galaxie ./cmd/galaxie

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
