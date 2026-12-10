BIN_DIR   := $(CURDIR)/bin
PROTO_DIR := contracts/proto
GEN_DIR   := internal/generated
PUSH_PROTO := push/v1/push.proto
PUSH_PKG   := github.com/xotapy-main/courseGo/internal/generated/push/v1;pushv1

.PHONY: tools generate lint test test-integration migrate migrate-down build run

tools:
	GOBIN=$(BIN_DIR) go install tool

generate: tools
	go tool oapi-codegen \
		-generate types,chi-server \
		-package api \
		-o internal/generated/api.gen.go \
		contracts/openapi/trip-service.openapi.yaml
	protoc \
		--plugin=protoc-gen-go=$(BIN_DIR)/protoc-gen-go \
		--plugin=protoc-gen-go-grpc=$(BIN_DIR)/protoc-gen-go-grpc \
		--go_out=$(GEN_DIR) --go_opt=paths=source_relative \
		--go-grpc_out=$(GEN_DIR) --go-grpc_opt=paths=source_relative \
		-I $(PROTO_DIR) $(PROTO_DIR)/trip/v1/trip_service.proto
	protoc \
		--plugin=protoc-gen-go=$(BIN_DIR)/protoc-gen-go \
		--plugin=protoc-gen-go-grpc=$(BIN_DIR)/protoc-gen-go-grpc \
		--go_out=$(GEN_DIR) --go_opt=paths=source_relative \
		--go-grpc_out=$(GEN_DIR) --go-grpc_opt=paths=source_relative \
		--go_opt='M$(PUSH_PROTO)=$(PUSH_PKG)' \
		--go-grpc_opt='M$(PUSH_PROTO)=$(PUSH_PKG)' \
		-I $(PROTO_DIR) $(PROTO_DIR)/$(PUSH_PROTO)
	go generate ./...

lint:
	golangci-lint run ./...

test:
	go test -race ./...
	go test -coverprofile=coverage.out ./internal/domain/... ./internal/usecase/...

test-integration:
	go test -v -tags=integration ./internal/repository/... ./internal/consumer/...

migrate:
	goose -dir migrations postgres "$$DATABASE_URL" up

migrate-down:
	goose -dir migrations postgres "$$DATABASE_URL" down

build:
	go build -o bin/service cmd/service/main.go

run: build
	./bin/service