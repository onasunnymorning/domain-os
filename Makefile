# Makefile for Domain OS
# Consolidated commands for development, testing, and deployment

.PHONY: help clean-docker local askg test-askg test-eval test-askg-eval

# Default target
.DEFAULT_GOAL := help

# Variables
BRANCH := $(shell git branch --show-current)
TAG := $(subst /,-,$(BRANCH))
GIT_SHA := $(shell git rev-parse HEAD)
VERSION := $(shell git describe --tags --always 2>/dev/null | sed 's/^v//' || echo dev)
DOPPLER := doppler run --
DOCKER_COMPOSE := docker compose
COMPOSE_FILE := docker-compose.yml
COMPOSE_CI_FILE := docker-compose-ci.yml
# The CI compose file runs under its own project so its `down -v` can only ever
# remove its own volumes. Sharing `domain-os` with the dev stack meant
# `make test-integration` deleted domain-os_db along with the test data.
COMPOSE_CI_PROJECT := domain-os-ci
COMPOSE_LOCAL_FILE := docker-compose.local.yml

# The local stack. No Doppler: local development must work with nothing but a
# checkout, Docker, and a copied .env — see docs/LOCAL_ENV_PHASE0_INVENTORY.md.
# The override file forces local builds, remaps privileged ports, and swaps the
# live IANA registrar fetch for the offline synthetic seeder.
COMPOSE_LOCAL := $(DOCKER_COMPOSE) -f $(COMPOSE_FILE) -f $(COMPOSE_LOCAL_FILE)

# Host port for the throwaway unit-test Postgres. Deliberately not 5432: that is
# where `make dev` publishes the dev database, and the suite has to be runnable
# while the dev stack is up.
TEST_DB_PORT ?= 5433

# One-shot services: they run a task to completion and exit, rather than staying
# up. `docker compose up --wait` treats *any* container exit as a failure — even
# exit 0 — so leaving these in the --wait set makes `make dev` return non-zero
# on a completely successful run. They are held back with --scale N=0 and then
# run to completion in list order (minio-setup provisions the buckets that later
# steps expect). Add any new one-shot service here.
ONESHOT_SERVICES := minio-setup admin-init
ONESHOT_SCALE_ZERO := $(foreach s,$(ONESHOT_SERVICES),--scale $(s)=0)
LDFLAGS := -s -w \
  -X github.com/onasunnymorning/domain-os/internal/buildinfo.Version=$(VERSION) \
  -X github.com/onasunnymorning/domain-os/internal/buildinfo.GitSHA=$(GIT_SHA)

help: ## Show this help message
	@echo 'Domain OS - Makefile Commands'
	@echo ''
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

###################
# Development
###################

dev: .env doctor-quiet ## Cold machine -> running stack, migrated and seeded
	@echo "==> Building and starting the local stack (this takes a few minutes on a cold machine)..."
	@# Long-running services first; the one-shots are held back — see
	@# ONESHOT_SERVICES above for why.
	@$(COMPOSE_LOCAL) --profile essential up -d --build --wait $(ONESHOT_SCALE_ZERO)
	@echo "==> Provisioning buckets and seeding the database (synthetic data, no network)..."
	@# Run each one-shot to completion, propagating its exit code. --no-deps
	@# because everything they need is already healthy from the step above.
	@for s in $(ONESHOT_SERVICES); do \
		$(COMPOSE_LOCAL) --profile essential run --rm --no-deps $$s || exit 1; \
	done
	@echo ""
	@echo "Stack is up and seeded."
	@echo ""
	@echo "  Admin API      http://localhost:8080          (Swagger at /swagger/index.html)"
	@echo "  Temporal UI    http://localhost:8081"
	@echo "  MinIO console  http://localhost:9001          (minioadmin / minioadmin)"
	@echo "  Postgres       localhost:5432                 (make shell-db)"
	@echo "  EPP            localhost:7700                 (container port 700)"
	@echo ""
	@echo "  Seeded: 1 TLD (.test), 6 registrars, 9 domains across lifecycle states."
	@echo "  Next:   make test        run the suite against this stack"
	@echo "          make dev-frontend  start the admin UI on :3002"

# The escrow key store (issue #429) is opt-in locally: it is a separate
# container, and everything except private escrow keys works without it.
keystore: ## Start LocalStack as the escrow key store, for escrow key development
	@echo "==> Starting LocalStack (Secrets Manager)..."
	@$(COMPOSE_LOCAL) --profile keystore up -d --wait localstack
	@if grep -q '^ESCROW_CUSTODY_BACKEND="\?aws-secrets-manager' .env 2>/dev/null; then \
		echo "==> Restarting the api and worker against it..."; \
		$(COMPOSE_LOCAL) --profile essential up -d --no-deps api worker; \
		echo ""; \
		echo "Key store is up. Escrow keys are managed in the admin UI under Escrow keys."; \
	else \
		echo ""; \
		echo "LocalStack is up, but the api and worker still have ESCROW_CUSTODY_BACKEND=none."; \
		echo "Set this in .env, then re-run 'make keystore':"; \
		echo ""; \
		echo "    ESCROW_CUSTODY_BACKEND=\"aws-secrets-manager\""; \
		echo ""; \
	fi

# Creates .env on first run. Never overwrites an existing one, so your local
# edits are safe; delete .env and re-run to get a clean copy.
.env: .env.example
	@if [ ! -f .env ]; then \
		echo "==> No .env found; copying .env.example -> .env"; \
		cp .env.example .env; \
	else \
		echo "==> .env is older than .env.example — new variables may have been added."; \
		echo "    Compare with: diff <(sort .env) <(sort .env.example)"; \
		touch .env; \
	fi

down: ## Stop services, retain volumes
	@echo "==> Stopping the local stack (volumes retained)..."
	@$(COMPOSE_LOCAL) --profile full down --remove-orphans
	@echo "Stopped. Data is retained — 'make dev' resumes where you left off."

reset: ## Destroy volumes and state; next 'make dev' is a first-ever run
	@echo "==> Destroying the local stack and all its data..."
	@$(COMPOSE_LOCAL) --profile full down -v --remove-orphans
	@docker rm -f testdb testdb-api testdb-cov 2>/dev/null || true
	@echo "Reset complete. The next 'make dev' starts from an empty database."

dev-logs: ## Follow logs for all running services
	@$(COMPOSE_LOCAL) logs -f

dev-doppler: ## Start the stack using Doppler for secrets (maintainer flow, needs a Doppler login)
	@echo "Starting essential services via Doppler..."
	@export BRANCH=$(TAG) && $(DOPPLER) $(DOCKER_COMPOSE) --profile essential up -d

dev-build: ## Rebuild and start essential services
	@echo "Building and starting services for branch $(BRANCH) with commit $(GIT_SHA)..."
	@export GIT_SHA=$(GIT_SHA) && $(COMPOSE_LOCAL) --profile essential up -d --build --wait

dev-frontend: ## Start the Next.js frontend development server
	@echo "Starting frontend development server..."
	@cd frontend && $(DOPPLER) npm run dev

local: ## Start local development with Tilt (Native/Hybrid Mode)
	@echo "Starting Tilt local development environment (Native Mode)..."
	@TILT_MODE=native $(DOPPLER) tilt up

local-docker: ## Start local development with Tilt (Docker Mode)
	@echo "Starting Tilt local development environment (Docker Mode)..."
	@TILT_MODE=docker $(DOPPLER) tilt up

doctor: ## Preflight: Docker, ports, toolchain, .env — prints actionable failures
	@bash scripts/doctor.sh

# Same checks, silent unless something is actually broken. `make dev` depends on
# this so a missing Docker daemon or a taken port is reported as itself, rather
# than as a compose stack trace three minutes later.
doctor-quiet:
	@bash scripts/doctor.sh --quiet

askg: ## Run Ask G support agent (usage: make askg Q="What is the status of example.best?")
	@$(DOPPLER) sh -c 'DB_HOST=localhost go run ./cmd/askg "$(Q)"'

stop: ## Stop all running services
	@echo "Stopping all services..."
	@$(DOPPLER) $(DOCKER_COMPOSE) --profile essential down

stop-full: ## Stop all services and remove volumes
	@echo "Stopping all services and removing volumes..."
	@$(DOPPLER) $(DOCKER_COMPOSE) --profile full down -v

clean: ## Clean up containers, volumes, and build artifacts
	@echo "Cleaning up..."
	@docker container rm -f domain-os-db-1 2>/dev/null || true
	@docker volume rm domain-os_db 2>/dev/null || true
	@rm -rf bin/
	@rm -f coverage.out coverage.html
	@go clean -testcache

clean-docker: ## Nuclear cleanup of all domain-os Docker resources
	@echo "Removing all domain-os containers, networks, and volumes..."
	@$(DOPPLER) $(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile full down -v --remove-orphans 2>/dev/null || true
	@$(DOPPLER) $(DOCKER_COMPOSE) -f $(COMPOSE_CI_FILE) -p $(COMPOSE_CI_PROJECT) down -v --remove-orphans 2>/dev/null || true
	@docker ps -aq --filter label=com.docker.compose.project=domain-os \
		| xargs docker rm -f 2>/dev/null || true
	@docker ps -aq --filter label=com.docker.compose.project=$(COMPOSE_CI_PROJECT) \
		| xargs docker rm -f 2>/dev/null || true
	@docker network ls -q --filter name=domain-os \
		| xargs docker network rm 2>/dev/null || true
	@docker volume ls -q --filter name=domain-os \
		| xargs docker volume rm 2>/dev/null || true
	@echo "Done. All domain-os Docker resources removed."

###################
# Testing
###################

test: test-unit ## Full suite, green against the dev stack

# Runs the whole suite against a throwaway Postgres.
#
# Two things here are deliberate:
#
#   * The test database is published on $(TEST_DB_PORT), not 5432. `make dev`
#     holds 5432, and "run the tests right after starting the stack" has to work
#     without stopping anything first.
#
#   * No `go tool cover -html`. That opens a browser window on success, which is
#     wrong for a command people run to check their setup and wrong for anything
#     non-interactive. Use `make test-coverage` when you want the HTML report.
test-unit: ## Run unit tests with coverage (no browser; see test-coverage for HTML)
	@echo "==> Starting throwaway test database on port $(TEST_DB_PORT)..."
	@bash .github/scripts/setup-test-db.sh testdb $(TEST_DB_PORT)
	@echo "==> Running tests..."
	@TEST_DB_PORT=$(TEST_DB_PORT) go test ./... -coverpkg=./... -coverprofile=coverage.out; \
		status=$$?; \
		echo "==> Stopping test database..."; \
		docker rm -f testdb >/dev/null 2>&1 || true; \
		if [ $$status -eq 0 ]; then \
			echo ""; \
			go tool cover -func=coverage.out | tail -1; \
			echo "Suite green."; \
		fi; \
		exit $$status

.PHONY: fuzz-epp
FUZZTIME ?= 1m
fuzz-epp: ## Fuzz the EPP frame scanner and command pipeline, FUZZTIME each (default 1m)
	@go test ./internal/interface/epp/ -run '^$$' -fuzz '^FuzzScanFrame$$' -fuzztime $(FUZZTIME)
	@go test ./internal/interface/epp/ -run '^$$' -fuzz '^FuzzDispatch$$' -fuzztime $(FUZZTIME)
	@go test ./internal/interface/epp/schema/ -run '^$$' -fuzz '^FuzzModelsAgreeWithXmllint$$' -fuzztime $(FUZZTIME)

.PHONY: alerts-check
alerts-check: ## Check the Prometheus config, alert rules and their unit tests with promtool (needs Docker)
	@docker run --rm -v "$(CURDIR)/prometheus:/etc/prometheus" --entrypoint promtool prom/prometheus:v3.10.0 check config /etc/prometheus/prometheus.yaml
	@docker run --rm -v "$(CURDIR)/prometheus:/etc/prometheus" -w /etc/prometheus/tests --entrypoint promtool prom/prometheus:v3.10.0 test rules epp.rules.test.yml rdap.rules.test.yml tmch.rules.test.yml registrar.rules.test.yml

test-integration: ## [LEGACY FALLBACK] Run Postman/Newman integration tests (requires Doppler + API keys)
	@echo "Running integration tests with Postman/Newman..."
	@echo "NOTE: This requires POSTMAN_COLLECTION_ID, POSTMAN_ENVIRONMENT_ID, and POSTMAN_API_KEY in Doppler"
	@echo "Cleaning up previous test environment..."
	@COMPOSE_PROJECT_NAME=$(COMPOSE_CI_PROJECT) $(DOPPLER) $(DOCKER_COMPOSE) \
		-p $(COMPOSE_CI_PROJECT) -f $(COMPOSE_CI_FILE) down -v --remove-orphans 2>/dev/null || true
	@docker ps -aq --filter label=com.docker.compose.project=$(COMPOSE_CI_PROJECT) \
		| xargs docker rm -f 2>/dev/null || true
	@docker network rm $(COMPOSE_CI_PROJECT)_dos 2>/dev/null || true
	@docker volume rm $(COMPOSE_CI_PROJECT)_temporal_pgdata 2>/dev/null || true
	@echo "Building image for branch $(BRANCH) with commit $(GIT_SHA)..."
	@docker build -t gprins/domain-os-api:$(TAG) \
		--build-arg VERSION=$(VERSION) \
		--build-arg GIT_SHA=$(GIT_SHA) .
	@echo "Starting integration test containers (will run Postman tests via Newman)..."
	@export BRANCH=$(TAG) && COMPOSE_PROJECT_NAME=$(COMPOSE_CI_PROJECT) $(DOPPLER) \
		$(DOCKER_COMPOSE) -p $(COMPOSE_CI_PROJECT) --profile essential -f $(COMPOSE_CI_FILE) \
		up --remove-orphans --abort-on-container-exit --exit-code-from test; \
	EXIT_CODE=$$?; \
	echo "Cleaning up integration test containers..."; \
	COMPOSE_PROJECT_NAME=$(COMPOSE_CI_PROJECT) $(DOPPLER) $(DOCKER_COMPOSE) \
		-p $(COMPOSE_CI_PROJECT) -f $(COMPOSE_CI_FILE) down -v --remove-orphans 2>/dev/null || true; \
	docker network rm $(COMPOSE_CI_PROJECT)_dos 2>/dev/null || true; \
	exit $$EXIT_CODE
	@echo "Integration tests complete!"

test-api: ## Run Go-native API integration tests (replaces Newman/Postman)
	@echo "Starting API integration test database..."
	@docker rm -f testdb-api 2>/dev/null || true
	@docker run --rm -d \
		-e POSTGRES_HOST_AUTH_METHOD=scram-sha-256 \
		-e POSTGRES_INITDB_ARGS=--auth-host=scram-sha-256 \
		-e POSTGRES_PASSWORD=unittest \
		-e POSTGRES_USER=postgres \
		-e POSTGRES_DB=dos_integration_tests \
		--name testdb-api \
		-p 5433:5432 \
		postgres:16.1 \
		-c ssl=on \
		-c ssl_cert_file=/etc/ssl/certs/ssl-cert-snakeoil.pem \
		-c ssl_key_file=/etc/ssl/private/ssl-cert-snakeoil.key
	@echo "Waiting for database to be ready..."
	@sleep 3
	@echo "Running API integration tests..."
	@TEST_DB_PORT=5433 TEST_DB_SSLMODE=require \
		go test ./internal/interface/rest/tests/... -v -count=1; \
	EXIT_CODE=$$?; \
	echo "Stopping API integration test database..."; \
	docker stop testdb-api 2>/dev/null || true; \
	docker rm -f testdb-api 2>/dev/null || true; \
	exit $$EXIT_CODE

test-coverage: ## Generate detailed coverage report (unit tests)
	@echo "Running tests with coverage..."
	@go test ./... -coverprofile=coverage.out -covermode=atomic
	@go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"

test-api-coverage: ## Generate API integration test coverage report (HTML)
	@echo "🧪 Starting test database for coverage..."
	@docker rm -f testdb-cov 2>/dev/null || true
	@docker run --rm -d --name testdb-cov -p 5433:5432 \
		-e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=unittest \
		-e POSTGRES_DB=dos_integration_tests postgres:16.1
	@echo "Waiting for database to be ready..."
	@sleep 3
	@echo "Running API integration tests with coverage..."
	@TEST_DB_PORT=5433 go test -count=1 \
		-coverprofile=api-coverage.out \
		-coverpkg=./internal/interface/rest/...,./internal/application/...,./pkg/domain/... \
		./internal/interface/rest/tests/... && \
		go tool cover -html=api-coverage.out -o api-coverage.html && \
		echo "" && \
		go tool cover -func=api-coverage.out | tail -1 && \
		echo "API coverage report generated: api-coverage.html" ; \
	EXIT_CODE=$$?; \
	docker stop testdb-cov 2>/dev/null || true; \
	exit $$EXIT_CODE

test-epp: ## Run EPP-specific tests
	@echo "Running EPP tests..."
	@go test ./cmd/epp/... ./internal/interface/epp/... -v -race -short
	@go test -tags eppcli ./cmd/cli/epp/... -v -race -short

test-explore: ## Run the Explore public API's tests
	@go test ./cmd/api/explore/... ./internal/interface/rest/public/... -race -short
	@go test ./internal/application/services/ ./pkg/domain/entities/ ./internal/config/ -run 'Explore' -race -short

test-rdap: ## Run RDAP-specific tests
	@go test ./cmd/rdap/... ./internal/interface/rdap/... ./internal/infrastructure/tlsconfig/... -v -race -short

rst-epp: ## ICANN RST v2.0 EPP readiness scoreboard (ADR 0015)
	@out=$$(mktemp); \
	go test -count=1 -run '^TestRST' -v ./internal/interface/epp/ > $$out 2>&1; status=$$?; \
	echo "RST v2.0 StandardEPP (pinned: internal/interface/epp/testdata/rst/PROVENANCE.md)"; \
	grep -E '^\s+--- (PASS|FAIL|SKIP): TestRST_[^/]+/' $$out | sed -E 's/^ +--- //; s/ \([0-9.]+s\)$$//'; \
	echo ""; echo "Pending and operational reasons:"; \
	grep -E 'RST (pending|operational)' $$out | sed -E 's/^ +rst_epp_test.go:[0-9]+: /  /' | sort | uniq -c | sort -rn; \
	echo ""; \
	printf "passed %s  failed %s  pending %s  operational %s\n" \
		"$$(grep -cE '^\s+--- PASS: TestRST_[^/]+/' $$out)" \
		"$$(grep -cE '^\s+--- FAIL: TestRST_[^/]+/' $$out)" \
		"$$(grep -cE 'RST pending:' $$out)" \
		"$$(grep -cE 'RST operational' $$out)"; \
	if [ $$status -ne 0 ]; then echo ""; grep -E -- '--- FAIL|Error' $$out | head -40; fi; \
	rm -f $$out; exit $$status

rst-rdap: ## ICANN RST v2.0 RDAP readiness scoreboard (ADR 0015)
	@out=$$(mktemp); \
	go test -count=1 -run '^TestRST' -v ./internal/interface/rdap/ > $$out 2>&1; status=$$?; \
	echo "RST v2.0 StandardRDAP (pinned: internal/interface/rdap/testdata/rst/PROVENANCE.md)"; \
	grep -E '^\s+--- (PASS|FAIL|SKIP): TestRST_[^/]+/' $$out | sed -E 's/^ +--- //; s/ \([0-9.]+s\)$$//'; \
	echo ""; echo "Pending and operational reasons:"; \
	grep -E 'RST (pending|operational)' $$out | sed -E 's/^ +[a-z_]+_test.go:[0-9]+: /  /' | sort | uniq -c | sort -rn; \
	echo ""; \
	printf "passed %s  failed %s  pending %s  operational %s\n" \
		"$$(grep -cE '^\s+--- PASS: TestRST_[^/]+/' $$out)" \
		"$$(grep -cE '^\s+--- FAIL: TestRST_[^/]+/' $$out)" \
		"$$(grep -cE 'RST pending:' $$out)" \
		"$$(grep -cE 'RST operational' $$out)"; \
	if [ $$status -ne 0 ]; then echo ""; grep -E -- '--- FAIL|Error' $$out | head -40; fi; \
	rm -f $$out; exit $$status

RDAPCT_VERSION := 3.1.0
RDAPCT_SHA256  := e0d0d2002e8d2e933426c25712be5137bc629d3b081e042d6ffdcc42309e1a42
RDAPCT_DIR     := .cache/rdapct

.PHONY: rdapct rst-rdap-docker
rdapct: ## Fetch the pinned RDAP Conformance Tool and its IANA datasets into .cache/rdapct (needs Java 21, or RDAPCT_DOCKER=1)
	@mkdir -p $(RDAPCT_DIR)
	@if [ ! -f $(RDAPCT_DIR)/rdapct-$(RDAPCT_VERSION).jar ]; then \
		echo "Downloading rdapct $(RDAPCT_VERSION)..."; \
		curl -fsSL -o $(RDAPCT_DIR)/rdapct-$(RDAPCT_VERSION).jar \
			https://github.com/icann/rdap-conformance-tool/releases/download/v$(RDAPCT_VERSION)/rdapct-$(RDAPCT_VERSION).jar; \
	fi
	@echo "$(RDAPCT_SHA256)  $(RDAPCT_DIR)/rdapct-$(RDAPCT_VERSION).jar" | shasum -a 256 -c - >/dev/null \
		|| { echo "rdapct-$(RDAPCT_VERSION).jar does not match the pinned checksum"; rm -f $(RDAPCT_DIR)/rdapct-$(RDAPCT_VERSION).jar; exit 1; }
	@if [ ! -f $(RDAPCT_DIR)/datasets/.complete ]; then \
		echo "Fetching the tool's IANA datasets..."; \
		rm -rf $(RDAPCT_DIR)/datasets; \
		RDAPCT_FETCH_DATASETS=1 go test -count=1 -run 'TestRST_RDAPConformanceTool/rdap-04' ./internal/interface/rdap/ >/dev/null \
			|| { echo "fetching the datasets failed; run again (needs Java 21 and rdap.conformance.internal, or RDAPCT_DOCKER=1)"; exit 1; }; \
		touch $(RDAPCT_DIR)/datasets/.complete; \
	fi
	@echo "rdapct $(RDAPCT_VERSION) and its datasets are in $(RDAPCT_DIR)"

rst-rdap-docker: ## make rst-rdap, with the conformance tool run in a Java container (Docker Desktop: it reaches the server as host.docker.internal)
	@RDAPCT_DOCKER=1 $(MAKE) rdapct
	@RDAPCT_DOCKER=1 $(MAKE) rst-rdap

test-askg: ## Run Ask G orchestrator tests
	@echo "Running Ask G tests..."
	@go test ./internal/askg/... -v -count=1

test-eval: ## Run deterministic eval case validation (no API key needed)
	@echo "Running deterministic eval case validation..."
	@go test ./internal/askg/eval/... -run TestEvalFixtureCases -v -count=1

test-askg-eval: ## Run Ask G agent evals (live API, requires ANTHROPIC_API_KEY via Doppler)
	@echo "Running Ask G evals (live model)..."
	@$(DOPPLER) go test ./internal/askg/eval/... -tags eval -v -count=1 -timeout 600s -run TestEvalSuite_AllCategories

###################
# Local CI (mirrors GitHub Actions)
###################

hooks: ## Install the git hooks in .githooks (pre-push runs ci-arch + ci-lint + secrets). Once per clone; covers all worktrees
	@git config core.hooksPath .githooks
	@echo "✅ core.hooksPath = .githooks (pre-push gate active; 'git push --no-verify' skips it once)"

ci-local: ci-preflight ci-envcheck ci-lint ci-arch build-all ci-test-backend ci-test-frontend ci-security test-api ## Run the full CI pipeline locally (lint + arch gate + build + test + frontend + security + API integration)
	@echo ""
	@echo "✅ All CI checks passed locally! Safe to push."

ci-preflight: ## Kill any stale test containers that could conflict with CI (testdb, testdb-api, testdb-cov)
	@echo "🧹 Cleaning up stale test containers on port 5432/5433..."
	@docker rm -f testdb testdb-api testdb-cov 2>/dev/null || true
	@echo "✅ Pre-flight clean complete."

ci-envcheck: ## Check env var registry and deployment contract for drift
	@echo "🔍 Checking env var registry drift..."
	@go test -run 'TestEnvRegistryDrift|TestRegistryNoDuplicates|TestRegistryHasDescriptions' ./internal/config/...
	@echo "✅ Env var registry is in sync with code."
	@echo "🔍 Checking deployment contract drift..."
	@if ! go test -run 'TestContractDrift' ./internal/config/...; then \
		echo "⚠️  Contract drift detected! Automatically regenerating deploy/contract.json..."; \
		$(MAKE) generate-contract; \
		echo "❌ contract.json has been updated. Please review the changes, commit them, and run make ci-local again."; \
		exit 1; \
	fi
	@echo "✅ deploy/contract.json is in sync with env registry."
	@echo "🔍 Checking .env.example drift..."
	@if ! go test -run 'TestEnvExampleDrift' ./internal/config/...; then \
		echo "⚠️  .env.example drift detected! Automatically regenerating..."; \
		$(MAKE) generate-env-example; \
		echo "❌ .env.example has been updated. Please review the changes, commit them, and run make ci-local again."; \
		exit 1; \
	fi
	@echo "✅ .env.example is in sync with env registry."

ci-lint: ci-lint-go ci-lint-frontend ## Run all linters (Go + Frontend) — BLOCKING, mirrors the "Lint" CI job
	@echo "✅ Linters passed. Architectural rules are gated separately by 'make ci-arch'."

ci-lint-go: ## Go linters only (vet + golangci-lint) — the part of ci-lint that needs no node_modules
	@echo "🔍 Running Go vet..."
	@go vet ./...
	@echo "🔍 Running golangci-lint (BLOCKING)..."
	@golangci-lint run ./... || { \
		echo ""; \
		echo "❌ Lint failed. This pass is enforced as of #411."; \
		echo "   Fix the finding, or — if it is genuinely not a defect — silence it"; \
		echo "   at the site with a reason (//nolint:<linter> // why, or #nosec Gxxx -- why)."; \
		echo "   Never a bare nolint. If a whole rule does not fit this codebase,"; \
		echo "   make that case in .golangci.yml rather than suppressing it site by site."; \
		exit 1; \
	}

ci-lint-frontend: ## Frontend linters only (needs 'npm ci' in frontend/ first)
	@echo "🔍 Running frontend linters..."
	@cd frontend && npm run lint

secrets: ## Scan the working tree for secrets (BLOCKING) — CI only scans new commits
	@command -v gitleaks >/dev/null 2>&1 || { \
		echo "gitleaks not installed:  brew install gitleaks"; \
		echo "                    or:  go install github.com/zricethezav/gitleaks/v8@latest"; \
		exit 1; \
	}
	@echo "🔐 Scanning the working tree..."
	@gitleaks dir . --config .gitleaks.toml --redact --no-banner
	@echo "✅ Working tree is clean."

secrets-history: ## Scan all git history for secrets (informational — findings need rotation, not edits)
	@command -v gitleaks >/dev/null 2>&1 || { \
		echo "gitleaks not installed:  brew install gitleaks"; \
		echo "                    or:  go install github.com/zricethezav/gitleaks/v8@latest"; \
		exit 1; \
	}
	@echo "🔐 Scanning git history. This is informational: a secret already pushed"
	@echo "   cannot be un-published by editing a file — it has to be rotated."
	@gitleaks git . --config .gitleaks.toml --redact --no-banner || true
	@echo ""
	@echo "   This repository is public. Anything above was world-readable between"
	@echo "   the commit that added it and the one that removed it. See #411."

ci-arch: ## Enforce the architectural invariants (BLOCKING) — mirrors the "Architecture gate" CI job
	@echo "🏛  Enforcing architectural invariants from docs/INVARIANTS.md..."
	@echo "    INV-01 telemetry off the delivery path   INV-03 vendor LLM SDK boundary"
	@echo "    INV-07 errors wrapped with %w            INV-12 Temporal workflow logging"
	@echo "    INV-14 domain layer imports inward       INV-15 typed context keys"
	@echo "    INV-17 env read only at composition root  INV-18 adapters depend on ports"
	@echo "    INV-09 sentinels declared in the domain (architecture test)"
	@golangci-lint run --config .golangci.arch.yml ./... || { \
		echo ""; \
		echo "❌ Architecture gate FAILED. Each finding names the invariant it breaks."; \
		echo "   Read docs/INVARIANTS.md for the rule and why it exists."; \
		echo "   A deliberate exception goes in .golangci.arch.yml with a comment"; \
		echo "   saying why and what will remove it — never a bare nolint."; \
		exit 1; \
	}
	@echo "🏛  Checking INV-06 (workflow determinism)..."
	@go test -count=1 -run TestWorkflowDeterminism ./internal/application/workflows/
	@echo "🏛  Checking INV-09 (sentinel errors declared in the domain)..."
	@go test -count=1 -run 'TestSentinelsAreDeclaredInTheDomain|TestCountSentinels' ./internal/arch/
	@echo "✅ Architecture gate passed."

generate-contract: ## Regenerate deploy/contract.json from env registry + service metadata
	@go run ./cmd/tools/gencontract > deploy/contract.json
	@echo "✅ deploy/contract.json regenerated"

generate-env-example: ## Regenerate .env.example from the env var registry
	@go run ./cmd/tools/genenvexample > .env.example
	@echo "✅ .env.example regenerated"

ci-test-backend: ## Run Go tests matching CI (with race detector + DB health wait)
	@echo "🧪 Starting test database..."
	@.github/scripts/setup-test-db.sh testdb
	@echo "🧪 Running Go tests with race detector..."
	@go test -race -count=1 ./... -coverpkg=./... -coverprofile=coverage.out || \
		(docker stop testdb 2>/dev/null; exit 1)
	@go tool cover -func=coverage.out | tail -1
	@echo "🧪 Stopping test database..."
	@docker rm -f testdb 2>/dev/null || true

ci-test-frontend: ## Run frontend tests matching CI
	@echo "⚛️  Running frontend tests with coverage..."
	@cd frontend && npm ci --prefer-offline && npm run test:coverage
	@echo "✅ Frontend tests passed!"

ci-security: ## Run security scans (govulncheck + npm audit + Trivy)
	@echo "🔒 Running Go vulnerability check..."
	@govulncheck ./...
	@echo "🔒 Running npm audit..."
	@cd frontend && npm audit --omit=dev --audit-level=high
	@cd frontend && npm audit --audit-level=high || echo "⚠️  dev-dependency advisories (non-blocking, see above)"
	@echo "🔒 Running Trivy image scan..."
	@trivy image --severity CRITICAL,HIGH --exit-code 1 gprins/domain-os-api:$(TAG)
	@trivy image --severity CRITICAL,HIGH --exit-code 1 gprins/domain-os-worker:$(TAG)
	@trivy image --severity CRITICAL,HIGH --exit-code 1 gprins/domain-os-mcp:$(TAG)
	@echo "✅ Security scans passed!"

###################
# Build & Deploy
###################

build: ## Build the main API Docker image
	@echo "Building API image for branch $(BRANCH) version $(VERSION)..."
	@docker build -t gprins/domain-os-api:$(TAG) \
		--build-arg VERSION=$(VERSION) \
		--build-arg GIT_SHA=$(GIT_SHA) .

build-epp: ## Build the EPP server Docker image
	@echo "Building EPP server image for branch $(BRANCH) version $(VERSION)..."
	@docker build -t gprins/domain-os-epp:$(TAG) -f Dockerfile.epp \
		--build-arg VERSION=$(VERSION) \
		--build-arg GIT_SHA=$(GIT_SHA) .

build-rdap: ## Build the RDAP server Docker image
	@echo "Building RDAP server image for branch $(BRANCH) version $(VERSION)..."
	@docker build -t gprins/domain-os-rdap:$(TAG) -f Dockerfile.rdap \
		--build-arg VERSION=$(VERSION) \
		--build-arg GIT_SHA=$(GIT_SHA) .

build-explore: ## Build the Explore public API Docker image
	@echo "Building Explore API image for branch $(BRANCH) version $(VERSION)..."
	@docker build -t gprins/domain-os-explore:$(TAG) -f Dockerfile.explore \
		--build-arg VERSION=$(VERSION) \
		--build-arg GIT_SHA=$(GIT_SHA) .

build-whois: ## Build the WHOIS server Docker image
	@echo "Building WHOIS server image for branch $(BRANCH) version $(VERSION)..."
	@docker build -t gprins/domain-os-whois:$(TAG) -f ./cmd/whois/Dockerfile \
		--build-arg VERSION=$(VERSION) \
		--build-arg GIT_SHA=$(GIT_SHA) .

build-worker: ## Build the unified worker Docker image
	@echo "Building Unified Worker image for branch $(BRANCH) version $(VERSION)..."
	@docker build -t gprins/domain-os-worker:$(TAG) -f ./cmd/workers/unified/Dockerfile \
		--build-arg VERSION=$(VERSION) \
		--build-arg GIT_SHA=$(GIT_SHA) .

build-mcp: ## Build the MCP server Docker image
	@echo "Building MCP server image for branch $(BRANCH)..."
	@docker build -t gprins/domain-os-mcp:$(TAG) -f Dockerfile.mcp .

build-all: build build-worker build-epp build-rdap build-explore build-whois build-mcp ## Build all Docker images

push: build ## Build and push main API image to Docker Hub
	@echo "Pushing API image to Docker Hub..."
	@docker push gprins/domain-os-api:$(TAG)
	@docker scout quickview 2>/dev/null || true

push-epp: build-epp ## Build and push EPP server image to Docker Hub
	@echo "Pushing EPP server image to Docker Hub..."
	@docker push gprins/domain-os-epp:$(TAG)
	@docker scout quickview 2>/dev/null || true

push-rdap: build-rdap ## Build and push RDAP server image to Docker Hub
	@echo "Pushing RDAP server image to Docker Hub..."
	@docker push gprins/domain-os-rdap:$(TAG)
	@docker scout quickview 2>/dev/null || true

push-explore: build-explore ## Build and push Explore API image to Docker Hub
	@echo "Pushing Explore API image to Docker Hub..."
	@docker push gprins/domain-os-explore:$(TAG)
	@docker scout quickview 2>/dev/null || true

push-whois: build-whois ## Build and push WHOIS image to Docker Hub
	@echo "Pushing WHOIS server image to Docker Hub..."
	@docker push gprins/domain-os-whois:$(TAG)
	@docker scout quickview 2>/dev/null || true

push-all: push push-epp push-rdap push-whois ## Build and push all images to Docker Hub

###################
# Code Quality
###################

lint: ## Run linters
	@echo "Running linters..."
	@golangci-lint run ./... 2>/dev/null || echo "golangci-lint not installed, skipping..."

fmt: ## Format Go code
	@echo "Formatting code..."
	@go fmt ./...
	@goimports -w . 2>/dev/null || echo "goimports not installed, run: go install golang.org/x/tools/cmd/goimports@latest"

vet: ## Run go vet
	@echo "Running go vet..."
	@go vet ./...

###################
# Database
###################

db-migrate: ## Run database migrations (placeholder - implement as needed)
	@echo "Running database migrations..."
	@echo "TODO: Implement migration command"

db-reset: ## Reset the database (removes volume and recreates)
	@echo "Resetting database..."
	@$(DOPPLER) $(DOCKER_COMPOSE) stop db
	@docker volume rm domain-os_db 2>/dev/null || true
	@$(DOPPLER) $(DOCKER_COMPOSE) up -d db

db-dump: ## Dump the local PostgreSQL database (add SQL=1 for plain SQL format)
	@$(DOPPLER) sh -c 'DB_HOST=localhost ./scripts/pg-dump-local.sh $(if $(SQL),--sql,)'

db-validate-constraints: ## Report the name/tld_name CHECK constraints and validate them where the data is clean
	@$(DOPPLER) sh -c 'DB_HOST=localhost go run ./cmd/tools/dbconstraints'


###################
# Frontend
###################

frontend-install: ## Install frontend dependencies
	@echo "Installing frontend dependencies..."
	@cd frontend && npm install

frontend-build: ## Build frontend for production
	@echo "Building frontend..."
	@cd frontend && npm run build

frontend-lint: ## Lint frontend code
	@echo "Linting frontend..."
	@cd frontend && npm run lint

frontend-test: ## Run frontend tests
	@echo "Running frontend tests..."
	@cd frontend && npm test 2>/dev/null || echo "No frontend tests configured yet"

###################
# Utilities
###################

ps: ## Show running containers
	@$(DOCKER_COMPOSE) ps

logs: ## Show logs from all services
	@$(DOPPLER) $(DOCKER_COMPOSE) logs

logs-api: ## Show logs from admin API
	@$(DOPPLER) $(DOCKER_COMPOSE) logs -f admin-api

logs-epp: ## Show logs from EPP server
	@$(DOPPLER) $(DOCKER_COMPOSE) logs -f epp-server

logs-db: ## Show logs from database
	@$(DOPPLER) $(DOCKER_COMPOSE) logs -f db

restart: ## Restart all services
	@echo "Restarting services..."
	@$(DOPPLER) $(DOCKER_COMPOSE) restart

restart-api: ## Restart admin API service
	@echo "Restarting admin API..."
	@$(DOPPLER) $(DOCKER_COMPOSE) restart admin-api

shell-db: ## Open a shell in the database container
	@docker exec -it domain-os-db-1 psql -U postgres -d registry

shell-api: ## Open a shell in the API container
	@docker exec -it domain-os-admin-api-1 sh

###################
# Setup
###################

setup: ## Initial setup - install tools and dependencies
	@echo "Setting up development environment..."
	@go install github.com/swaggo/swag/cmd/swag@latest
	@go install golang.org/x/tools/cmd/goimports@latest
	@echo "Setup complete! Run 'make dev' to start services."

deps: ## Download Go dependencies
	@echo "Downloading Go dependencies..."
	@go mod download
	@go mod verify

deps-update: ## Update Go dependencies
	@echo "Updating Go dependencies..."
	@go get -u ./...
	@go mod tidy
