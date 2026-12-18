FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/twitch-hltb-bot ./cmd/bot

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/twitch-hltb-bot .
COPY manual_times.json .
ENV CACHE_FILE=/data/cache.db
ENV MANUAL_TIMES_FILE=/app/manual_times.json
RUN mkdir -p /data
VOLUME /data
CMD ["./twitch-hltb-bot"]
