FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETARCH
RUN arch="${TARGETARCH:-$(go env GOARCH)}" && \
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -o /out/twitch-hltb-bot ./cmd/bot

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/twitch-hltb-bot .
COPY internal/manual/manual_times.json ./internal/manual/manual_times.json
COPY internal/aliases/aliases.json ./internal/aliases/aliases.json
ENV CACHE_FILE=/data/cache.db
ENV MANUAL_TIMES_FILE=/app/internal/manual/manual_times.json
ENV ALIASES_FILE=/app/internal/aliases/aliases.json
RUN mkdir -p /data
VOLUME /data
CMD ["./twitch-hltb-bot"]
