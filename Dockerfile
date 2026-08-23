FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -o /out/yangquan-server ./cmd/server

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install --yes --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --system --uid 10001 app
WORKDIR /app
COPY --from=build /out/yangquan-server /app/yangquan-server
RUN mkdir -p /var/lib/yangquan && chown -R app:app /var/lib/yangquan
USER app
ENV YANGQUAN_DB=/var/lib/yangquan/yangquan.db YANGQUAN_ADDR=:8080
EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=2s --start-period=5s --retries=6 CMD curl --fail --silent http://127.0.0.1:8080/readyz || exit 1
ENTRYPOINT ["/app/yangquan-server"]
