# Variables
BINARY_NAME=hurion
BUILD_DIR=./bin
SCRIPT_PATH?=scenarios/full_workflow.jsonl
PORT?=8080
FLAGS?=
TEST_FLAGS?=-race

# Offline scenarios (see docs/SCRIPT_RUNNER.md)
SCRIPT?=
SCENARIO_CONFIG?=scenarios/config.yaml
SCENARIO_FLAGS?=--mock-discord --seed --config $(SCENARIO_CONFIG)
# Pin the environment that would change scenario output; an empty DB_PATH selects an in-memory database.
SCENARIO_ENV=DB_PATH= WEB_UI_BASE_URL=http://scenarios.invalid

# Docker variants run the same make targets in a Go image (no local Go toolchain needed)
DOCKER_GO_IMAGE?=golang:1.27
DOCKER_RUN=docker run --rm -v "$(CURDIR)":/src -w /src --user $$(id -u):$$(id -g) \
	-e HOME=/src/.cache/home -e GOMODCACHE=/src/.cache/gomod -e GOCACHE=/src/.cache/gobuild -e GOFLAGS -e TEST_FLAGS \
	$(DOCKER_GO_IMAGE)

# .PHONY tells make that these names are not files, but commands
.PHONY: all build build-web test test-unit test-integration test-workflow test-web test-scenarios generate clean run run-dev run-mock run-server stop-server scenario-build scenario scenarios scenario-docker scenarios-docker test-docker

# By default, running 'make' executes build
all: build

## generate: Run mockgen to create necessary mocks
generate:
	@echo "==> Generating mocks..."
	@go generate ./...
	@echo "==> Mocks generated successfully."

## test-unit: Run application/unit tests (depends on generate)
test-unit: generate
	@echo "==> Running unit tests (app)..."
	@go test -v $(TEST_FLAGS) ./app/...

## test-integration: Run integration tests (depends on generate)
test-integration: generate
	@echo "==> Running integration tests..."
	@go test -v $(TEST_FLAGS) ./integration/...

## test-workflow: Run workflow tests (depends on generate)
test-workflow: generate
	@echo "==> Running workflow tests..."
	@go test -v $(TEST_FLAGS) ./workflow/...

## test-web: Run web server tests (depends on generate)
test-web: generate
	@echo "==> Running web server tests..."
	@go test -v $(TEST_FLAGS) ./web/...

## test-scenarios: Run every scenarios/*.jsonl through the Go test (sequential by design; depends on generate)
test-scenarios: generate
	@echo "==> Running scenario tests..."
	@go test -v $(TEST_FLAGS) ./scenarios/...

## test: Generate mocks and run unit, integration, workflow, web, and scenario test suites
test: test-unit test-integration test-workflow test-web test-scenarios
	@echo "==> All tests completed successfully."

## test-docker: Run `make test` inside a Go container (no local Go needed)
test-docker:
	@mkdir -p .cache
	@$(DOCKER_RUN) make test

## coverage: Run tests with coverage and generate HTML report
coverage: generate
	@echo "==> Running tests with coverage..."
	@go test ./... -coverprofile=coverage.out
	@go tool cover -html=coverage.out -o coverage.html
	@echo "==> Coverage report generated at coverage.html"

## build: Compile the bot and save binary to ./bin
build:
	@echo "==> Formatting code..."
	@go fmt ./...
	@echo "==> Compiling binary..."
	@mkdir -p $(BUILD_DIR)
	@go build -o $(BUILD_DIR)/$(BINARY_NAME) app/main.go
	@echo "==> Done! Binary created at $(BUILD_DIR)/$(BINARY_NAME)"

## run: Build and execute the bot (compose flags via FLAGS="--seed --exporter")
run: build
	@echo "==> Starting bot..."
	@$(BUILD_DIR)/$(BINARY_NAME) $(FLAGS)

## run-dev: Full local development mode (--seed --exporter)
run-dev: build
	@echo "==> Starting bot in Dev Mode (--seed --exporter)..."
	@$(BUILD_DIR)/$(BINARY_NAME) --seed --exporter $(FLAGS)

## scenario-build: Compile the binary without reformatting sources (used by the scenario targets)
scenario-build:
	@echo "==> Compiling binary..."
	@mkdir -p $(BUILD_DIR)
	@go build -o $(BUILD_DIR)/$(BINARY_NAME) app/main.go

## scenario: Run one offline scenario (make scenario SCRIPT=scenarios/ac_review.jsonl). Prints EXIT <code> (0 pass, 1 step failed, 2 invalid script)
scenario: scenario-build
	@if [ -z "$(SCRIPT)" ]; then echo "usage: make scenario SCRIPT=scenarios/<name>.jsonl"; exit 2; fi
	@$(SCENARIO_ENV) $(BUILD_DIR)/$(BINARY_NAME) $(SCENARIO_FLAGS) $(FLAGS) --script $(SCRIPT); code=$$?; echo "EXIT $$code"; exit $$code

## scenarios: Run every scenarios/*.jsonl offline and summarize (exit 1 if any failed)
scenarios: scenario-build
	@failed=0; total=0; \
	for f in $$(ls scenarios/*.jsonl | sort); do \
		total=$$((total+1)); \
		$(SCENARIO_ENV) $(BUILD_DIR)/$(BINARY_NAME) $(SCENARIO_FLAGS) $(FLAGS) --script $$f; code=$$?; \
		if [ $$code -eq 0 ]; then echo "PASS $$f"; else echo "FAIL $$f (exit $$code)"; failed=$$((failed+1)); fi; \
	done; \
	echo "==> $$((total-failed))/$$total scenarios passed"; \
	if [ $$failed -ne 0 ]; then exit 1; fi

## scenario-docker: Like `make scenario` inside a Go container
scenario-docker:
	@mkdir -p .cache
	@$(DOCKER_RUN) make scenario SCRIPT=$(SCRIPT) FLAGS="$(FLAGS)"

## scenarios-docker: Like `make scenarios` inside a Go container
scenarios-docker:
	@mkdir -p .cache
	@$(DOCKER_RUN) make scenarios FLAGS="$(FLAGS)"

## run-mock: Alias of `scenario` for SCRIPT_PATH (default scenarios/full_workflow.jsonl)
run-mock: SCRIPT=$(SCRIPT_PATH)
run-mock: scenario

## build-web: Compile React frontend assets into web/dist
build-web:
	@echo "==> Compiling Web UI assets (pnpm build)..."
	@pnpm --dir web build
	@echo "==> Web UI assets compiled successfully."

## run-server: Build frontend assets and launch local Web UI dev server (customizable via PORT=9090 or FLAGS="-port 9090")
run-server: build-web
	@echo "==> Starting local Web UI dev server on port $(PORT)..."
	@PORT=$(PORT) go run web/cmd/main.go $(FLAGS)

## stop-server: Stop any running Web UI server using PID tracking with kill -0 validation
stop-server:
	@echo "==> Stopping Web UI server..."
	@if [ -f web/.server.pid ]; then \
		PID=$$(cat web/.server.pid); \
		if kill -0 $$PID 2>/dev/null; then \
			echo "==> Gracefully terminating Web UI server (PID $$PID)..."; \
			kill -15 $$PID 2>/dev/null || true; \
		else \
			echo "==> Stale PID file found ($$PID). Process is no longer running."; \
		fi; \
		rm -f web/.server.pid; \
	else \
		fuser -k $(PORT)/tcp 2>/dev/null || echo "No server running on port $(PORT)."; \
	fi

## clean: Remove binary and temporary files
clean:
	@echo "==> Cleaning..."
	@rm -rf $(BUILD_DIR)
	@echo "==> Folder $(BUILD_DIR) removed."
