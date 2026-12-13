# One image: the page, the API, and yt-dlp. The browser only talks to this process.
FROM node:22-alpine AS ui
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.26-alpine AS server
WORKDIR /src
COPY backend/go.mod ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -o /out/mytube ./cmd/server

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
ARG YTDLP_VERSION=2026.12.12
ADD https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}/yt-dlp_linux /usr/local/bin/yt-dlp
RUN chmod 0755 /usr/local/bin/yt-dlp \
    && chown root:root /usr/local/bin/yt-dlp
COPY --from=server /out/mytube /usr/local/bin/mytube
COPY --from=ui /src/dist /static
ENV PORT=8080 \
    STATIC_DIR=/static \
    YTDLP_BIN=/usr/local/bin/yt-dlp \
    HOME=/tmp \
    XDG_CACHE_HOME=/tmp
EXPOSE 8080
USER nobody
ENTRYPOINT ["/usr/local/bin/mytube"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD ["/usr/local/bin/mytube", "health"]
