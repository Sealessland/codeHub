SHELL := /usr/bin/bash

GOCACHE_DIR ?= /tmp/go-build-cache
GOTMPDIR_DIR ?= /tmp/go-tmp
GO_ENV := GOCACHE=$(GOCACHE_DIR) GOTMPDIR=$(GOTMPDIR_DIR)
GO := env $(GO_ENV) go

.PHONY: help prepare fmt test build run-api run-scheduler run-agent run-agent-gateway run-role-worker migrate demo-up demo-down compose-up compose-down compose-config

help:
	@echo "Targets:"
	@echo "  make prepare   - create Go cache directories"
	@echo "  make fmt       - gofmt code"
	@echo "  make test      - run tests"
	@echo "  make build     - build all binaries"
	@echo "  make run-api   - run api-server"
	@echo "  make run-scheduler - run scheduler"
	@echo "  make run-agent - run edge-agent"
	@echo "  make run-agent-gateway - run agent-gateway"
	@echo "  make run-role-worker - run codeagent-role-worker (requires CODEAGENT_ROLE)"
	@echo "  make migrate   - apply SQL migrations"
	@echo "  make demo-up   - start api-server and edge-agent in background"
	@echo "  make demo-down - stop background demo processes"
	@echo "  make compose-up   - start compose stack"
	@echo "  make compose-down - stop compose stack"
	@echo "  make compose-config - validate compose topology"

prepare:
	mkdir -p "$(GOCACHE_DIR)" "$(GOTMPDIR_DIR)" .run

fmt: prepare
	$(GO) fmt ./...

test: prepare
	$(GO) test ./...

build: prepare
	$(GO) build -buildvcs=false ./...

run-api: prepare
	$(GO) run -buildvcs=false ./cmd/api-server

run-scheduler: prepare
	$(GO) run -buildvcs=false ./cmd/scheduler

run-agent: prepare
	$(GO) run -buildvcs=false ./cmd/edge-agent

run-agent-gateway: prepare
	$(GO) run -buildvcs=false ./cmd/agent-gateway

run-role-worker: prepare
	$(GO) run -buildvcs=false ./cmd/codeagent-role-worker

migrate: prepare
	$(GO) run -buildvcs=false ./cmd/migrate

demo-up: prepare
	./scripts/dev/up.sh

demo-down:
	./scripts/dev/down.sh

compose-up:
	docker compose -f deployments/docker-compose.yaml up --build

compose-down:
	docker compose -f deployments/docker-compose.yaml down -v

compose-config:
	docker compose -f deployments/docker-compose.yaml config
