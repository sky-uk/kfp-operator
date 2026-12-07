include ../../common.mk
include ../../docker-targets.mk
include ../../help.mk

IMG := kfp-operator-run-completion-event-trigger

##@ Build

build: ## Build run-completion-event-trigger
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -o bin/run-completion-event-trigger ./cmd/main.go

##@ Development
generate: protoc-gen-go ## Generate the gRPC code from the proto definition
	protoc -I $(PROJECT_DIR) \
		--go_out=$(PROJECT_DIR) --go_opt=paths=source_relative \
		--go-grpc_out=$(PROJECT_DIR) --go-grpc_opt=paths=source_relative \
		$(PROJECT_DIR)/triggers/run-completion-event-trigger/proto/run_completion_event_trigger.proto

unit-test: ## Run unit tests
	go test ./... -tags=unit

functional-test: docker-build ## Run functional tests
	docker compose up -d
	go test ./... -tags=functional
	docker compose down

test: unit-test functional-test ## Run all tests
