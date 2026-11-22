GOHOSTOS:=$(shell go env GOHOSTOS)
GOPATH:=$(shell go env GOPATH)
VERSION=$(shell git describe --tags --always)

.PHONY: init
# init env
init:
	go install github.com/bufbuild/buf/cmd/buf@latest

.PHONY: config
# generate internal proto
config:
	buf generate --template buf.gen.config.yaml

.PHONY: api
# generate api proto
api:
	buf generate --template buf.gen.yaml

.PHONY: build
# build
build:
	mkdir -p bin/ && go build -ldflags "-X main.Version=$(VERSION)" -o ./bin/ ./...

.PHONY: generate
# generate
generate: wire
	go generate ./...
	go mod tidy

.PHONY: wire
# wire dependency injection
wire:
	cd cmd/b221 && wire

.PHONY: demo-infra
# start local redpanda
demo-infra:
	docker compose -f deploy/docker-compose.yaml up -d

.PHONY: demo
# run complete demo scenario
demo:
	@echo "Starting demo... Make sure b221 and agent-sim are running"
	@echo "Terminal 1: B221_DEV_JWT_SECRET=dev go run ./cmd/b221 -conf ./configs"
	@echo "Terminal 2: go run ./cmd/agent-sim"
	@echo "Terminal 3: make demo-infra && ./scripts/demo.sh"
	./scripts/demo.sh

.PHONY: test
# generate check and race tests
test:
	scripts/check_gen.sh
	go test -race -count=1 ./...

.PHONY: all
# generate all
all:
	make api
	make config
	make generate

# show help
help:
	@echo ''
	@echo 'Usage:'
	@echo ' make [target]'
	@echo ''
	@echo 'Targets:'
	@awk '/^[a-zA-Z\-\_0-9]+:/ { \
	helpMessage = match(lastLine, /^# (.*)/); \
		if (helpMessage) { \
			helpCommand = substr($$1, 0, index($$1, ":")); \
			helpMessage = substr(lastLine, RSTART + 2, RLENGTH); \
			printf "\033[36m%-22s\033[0m %s\n", helpCommand,helpMessage; \
		} \
	} \
	{ lastLine = $$0 }' $(MAKEFILE_LIST)

.DEFAULT_GOAL := help
