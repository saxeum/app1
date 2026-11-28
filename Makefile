APP := app1
CHART_VERSION ?= 0.4.1
GO ?= go
OAPI := go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0

LOAD_ENV := set -a; if [ -f .env ]; then . ./.env; fi; set +a

# A target says where it runs, in the text `make help` prints:
#
#   [host]    a process on your machine, reading .env
#   [docker]  a container, started by docker compose
#   [both]    a host process against the postgres container
#
# .env is read by host targets only, because that is what the compose api
# service replaces with the environment the chart gives the pod.

.DEFAULT_GOAL := help
.PHONY: help test lint build codegen codegen-check conformance image fmt run db-up db-migrate stack-up down

help: ## List targets (default)
	@grep -hE '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) \
	 | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

test: ## Unit tests; no database needed
	$(GO) test ./...

lint: ## Format and vet
	@out=$$(gofmt -l $$(find . -name '*.go' -type f)); if [ -n "$$out" ]; then echo "gofmt found unformatted files:"; echo "$$out"; exit 1; fi
	$(GO) vet ./...

build: ## Build both binaries into bin/
	CGO_ENABLED=0 $(GO) build -trimpath -o bin/app-api ./cmd/web
	CGO_ENABLED=0 $(GO) build -trimpath -o bin/app-migrate ./cmd/migrate

codegen: ## Regenerate the Go contract from spec/openapi.yaml
	$(OAPI) -config spec/oapi-codegen.yaml spec/openapi.yaml

codegen-check: ## Fail if the committed generated code is stale
	@tmp=$$(mktemp); cp internal/api/openapi.gen.go $$tmp; \
	 $(MAKE) --no-print-directory -s codegen; \
	 if ! diff -q $$tmp internal/api/openapi.gen.go >/dev/null; then \
	   echo "generated code is stale:"; diff -u $$tmp internal/api/openapi.gen.go | head -40; rm -f $$tmp; exit 1; \
	 fi; rm -f $$tmp

conformance: ## Render against the pinned foundry chart
	CHART_VERSION=$(CHART_VERSION) APP=$(APP) ./scripts/conformance.sh

image: ## Build the app image
	docker build -t $(APP)-api .

# ---- local development ---------------------------------------------------

fmt: ## [host] Format every Go file in place
	@gofmt -l -w .

run: ## [host] Run the API on :4000 from .env (needs db-up and db-migrate first)
	$(LOAD_ENV); $(GO) run ./cmd/web

db-up: ## [docker] Start Postgres only (:5432)
	docker compose up -d --wait postgres

db-migrate: ## [both] Apply pending migrations/*.sql (reads DATABASE_URL_OWNER)
	$(LOAD_ENV); $(GO) run ./cmd/migrate

stack-up: ## [docker] Build and start postgres and the api image (:4000)
	docker compose up -d --wait --build

down: ## [docker] Stop the containers (keeps the volume)
	docker compose down
