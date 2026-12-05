# Frontend assets
FROM node:alpine AS assets
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# Go binary
FROM golang:alpine AS binary
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-X app/actions.Version=${VERSION}" -o /out/app .

# Runtime: the panel drives Docker through its CLI, clones with git and dumps its own database (Postgres 17) with pg_dump.
FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata git docker-cli docker-cli-compose docker-cli-buildx postgresql17-client
WORKDIR /srv/deployin
COPY --from=binary /out/app ./app
COPY --from=assets /src/public ./public
RUN mkdir -p storage/app storage/logs storage/framework
# Sessions and cache live in Postgres: the web, worker and scheduler processes share them, a logout or "sign out
# device" revokes the session for real, and deploy locks hold across processes.
ENV APP_ENV=production APP_DEBUG=false SERVER_HOST=0.0.0.0 SERVER_PORT=3000 LOG_CHANNEL=stderr \
    SESSION_DRIVER=database CACHE_STORE=database
EXPOSE 3000
ENTRYPOINT ["./app"]
