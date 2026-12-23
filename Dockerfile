FROM golang:1.26 AS builder

WORKDIR /src

COPY go.mod go.sum ./
ENV GOPROXY=https://goproxy.cn,direct
RUN go mod download

COPY . .

RUN mkdir -p bin \
    && CGO_ENABLED=0 go build -ldflags "-s -w" -o ./bin/b221 ./cmd/b221

FROM debian:stable-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        netbase \
    && rm -rf /var/lib/apt/lists/* \
    && apt-get autoremove -y && apt-get autoclean -y

WORKDIR /app

COPY --from=builder /src/bin/b221 ./b221
COPY configs /data/conf

EXPOSE 8000
EXPOSE 9000
EXPOSE 8100

VOLUME /data/conf

CMD ["./b221", "-conf", "/data/conf"]