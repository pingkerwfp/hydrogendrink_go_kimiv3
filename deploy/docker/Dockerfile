FROM golang:1.24-alpine AS builder
WORKDIR /app
# Go 模块代理(默认国内镜像, 海外构建可用 --build-arg GOPROXY=https://proxy.golang.org,direct 覆盖)
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata && \
    cp /usr/share/zoneinfo/Asia/Shanghai /etc/localtime && \
    echo "Asia/Shanghai" > /etc/timezone
WORKDIR /app
COPY --from=builder /out/server /app/server
COPY configs/ /app/configs/
COPY migrations/ /app/migrations/
EXPOSE 8765
ENV CONFIG_PATH=/app/configs/config.docker.yaml
ENTRYPOINT ["/app/server"]
