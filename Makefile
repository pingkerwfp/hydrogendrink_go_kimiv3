.PHONY: build run test lint docker fmt tidy migrate-up help

APP=water-platform
BIN=./bin/server
MAIN=./cmd/server

help:
	@echo "Targets:"
	@echo "  build       构建二进制到 bin/"
	@echo "  run         本地运行"
	@echo "  test        运行测试"
	@echo "  lint        golangci-lint 检查"
	@echo "  fmt         gofmt + goimports"
	@echo "  tidy        go mod tidy"
	@echo "  docker      构建docker镜像"
	@echo "  docker-up   docker-compose 启动全套依赖+应用"
	@echo "  migrate-up  执行迁移(需mysql可用)"

build:
	@mkdir -p bin
	CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BIN) $(MAIN)

run:
	go run $(MAIN) -c configs/config.yaml

test:
	go test -race -cover ./...

lint:
	golangci-lint run ./...

fmt:
	gofmt -s -w .
	goimports -w .

tidy:
	go mod tidy

docker:
	docker build -t $(APP):latest -f deploy/docker/Dockerfile .

docker-up:
	docker compose -f deploy/docker/docker-compose.yml up -d --build

docker-down:
	docker compose -f deploy/docker/docker-compose.yml down

migrate-up:
	@echo "执行 migrations (确保mysql已启动)"
	mysql -h127.0.0.1 -P13306 -udev -pdev123 dev < migrations/001_init.sql
	mysql -h127.0.0.1 -P13306 -udev -pdev123 dev < migrations/002_product_pricing.sql
