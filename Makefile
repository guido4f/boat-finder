.PHONY: build build-local package check-remote rollback-remote full-deploy clean deploy deploy-config digest-remote probe-remote install-remote setup-db run test help

# Variables
REMOTE_USER := james
REMOTE_HOST := 192.168.1.20
REMOTE_PATH := /opt/boat-finder
BINARY_NAME := boat-finder
QUERY_BINARY := boat-query
PROBE_BINARY := probe-site
BUILD_DIR := ./build
BUNDLE := dist/boat-finder-linux.tar.gz
MIGRATE ?= 1

# On the target machine itself, run commands directly instead of over SSH.
ON_TARGET := $(shell hostname -I 2>/dev/null | tr ' ' '\n' | grep -qxF '$(REMOTE_HOST)' && echo 1)
ifeq ($(ON_TARGET),1)
REMOTE_SH := bash -c
REMOTE_TTY := bash -c
REMOTE_CP := cp
REMOTE_DEST :=
else
REMOTE_SH := ssh $(REMOTE_USER)@$(REMOTE_HOST)
REMOTE_TTY := ssh -t $(REMOTE_USER)@$(REMOTE_HOST)
REMOTE_CP := scp
REMOTE_DEST := $(REMOTE_USER)@$(REMOTE_HOST):
endif

# Build configuration
GO := go
GOFLAGS := -v
VERSION := 1.0.0+$(shell git describe --always --dirty 2>/dev/null || echo unknown)
LDFLAGS := -s -w -X main.version=$(VERSION)
REMOTE_ENV = REMOTE_USER="$(REMOTE_USER)" REMOTE_HOST="$(REMOTE_HOST)" REMOTE_PATH="$(REMOTE_PATH)" BUNDLE="$(BUNDLE)" ON_TARGET="$(ON_TARGET)" MIGRATE="$(MIGRATE)"

help: ## Show this help message
	@echo "Boat Finder - Makefile Commands"
	@echo "================================"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

build: clean ## Build binaries for Linux (for remote deployment)
	@echo "Building binaries for Linux..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -trimpath -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/scraper
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -trimpath -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(QUERY_BINARY) ./cmd/query
	@echo "Build complete: $(BUILD_DIR)/$(BINARY_NAME), $(BUILD_DIR)/$(QUERY_BINARY)"

build-local: clean ## Build binaries for local machine
	@echo "Building binaries for local machine..."
	@mkdir -p $(BUILD_DIR)
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/scraper
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(QUERY_BINARY) ./cmd/query
	@echo "Build complete"

clean: ## Clean build artifacts
	@echo "Cleaning build artifacts..."
	@rm -rf $(BUILD_DIR)
	@rm -f $(BINARY_NAME) $(QUERY_BINARY)

package: build ## Build the deployment bundle (dist/boat-finder-linux.tar.gz) without connecting
	@rm -rf $(BUILD_DIR)/bundle
	@mkdir -p dist $(BUILD_DIR)/bundle/bin $(BUILD_DIR)/bundle/db/migrations $(BUILD_DIR)/bundle/scripts
	@cp $(BUILD_DIR)/$(BINARY_NAME) $(BUILD_DIR)/$(QUERY_BINARY) $(BUILD_DIR)/bundle/bin/
	@cp db/changelog.xml $(BUILD_DIR)/bundle/db/
	@cp db/migrations/*.xml $(BUILD_DIR)/bundle/db/migrations/
	@cp $(filter-out scripts/remote.sh,$(wildcard scripts/*.sh)) $(BUILD_DIR)/bundle/scripts/
	@cp liquibase.properties config.example.json $(BUILD_DIR)/bundle/
	@cd $(BUILD_DIR)/bundle && find . -type f ! -name SHA256SUMS -exec sha256sum {} + > SHA256SUMS
	@tar -czf $(BUNDLE) --owner=0 --group=0 -C $(BUILD_DIR)/bundle .
	@echo "Packaged $(VERSION): $(BUNDLE)"

deploy: package ## Package, push to the server, migrate and install (leaves config.json alone)
	@$(REMOTE_ENV) bash scripts/remote.sh deploy

check-remote: ## Show what is installed on the server and whether it is ready
	@$(REMOTE_ENV) bash scripts/remote.sh check

rollback-remote: ## Swap the server back to the previously deployed binaries
	@$(REMOTE_ENV) bash scripts/remote.sh rollback

deploy-config: ## Overwrite the remote config.json with your local copy (holds SMTP secrets)
	@test -f config.json || { \
		echo "No local config.json - it is gitignored, so the server's copy is the only one."; \
		echo "Edit it in place instead:"; \
		echo "  $(REMOTE_TTY) 'nano $(REMOTE_PATH)/config.json'"; \
		exit 1; \
	}
	@echo "Overwriting $(REMOTE_PATH)/config.json with the local copy..."
	$(REMOTE_CP) config.json $(REMOTE_DEST)$(REMOTE_PATH)/

install-remote: ## Install database and Liquibase on remote server
	@echo "Installing PostgreSQL and Liquibase on remote server..."
	$(REMOTE_TTY) "cd $(REMOTE_PATH) && sudo ./install-db.sh"
	$(REMOTE_SH) "cd $(REMOTE_PATH) && ./install-liquibase.sh"

install-playwright: ## Install Playwright on remote server
ifeq ($(ON_TARGET),1)
	@echo "Already on the target: run 'make install-playwright-local' instead."
else
	@echo "Installing Playwright drivers on remote server..."
	@echo "Copying Playwright driver and browsers from local cache..."
	$(REMOTE_SH) "mkdir -p ~/.cache/ms-playwright ~/.cache/ms-playwright-go"
	rsync -az --delete ~/.cache/ms-playwright/ $(REMOTE_USER)@$(REMOTE_HOST):~/.cache/ms-playwright/
	rsync -az --delete ~/.cache/ms-playwright-go/ $(REMOTE_USER)@$(REMOTE_HOST):~/.cache/ms-playwright-go/
	@echo "Playwright installation complete!"
endif

install-playwright-local: ## Install Playwright locally (run this first on dev machine)
	@echo "Installing Playwright drivers locally..."
	go run github.com/playwright-community/playwright-go/cmd/playwright@v0.5200.1 install chromium
	@echo "Local Playwright installation complete!"

setup-db: ## Setup database on remote server
	@echo "Setting up database on remote server..."
	$(REMOTE_TTY) "cd $(REMOTE_PATH) && sudo ./setup-db.sh"

migrate-remote: ## Run Liquibase migrations on remote server
	@echo "Running database migrations on remote server..."
	$(REMOTE_SH) "cd $(REMOTE_PATH) && ~/liquibase/liquibase --defaults-file=liquibase.properties update"

run-remote: ## Run the scraper once on remote server
	$(REMOTE_SH) "cd $(REMOTE_PATH) && ./run.sh -once"

probe-remote: ## Render a URL on the server and report how it can be scraped (URL=... [FRAGMENT=...])
	@test -n "$(URL)" || { echo "usage: make probe-remote URL=https://... [FRAGMENT=/boat-for-sale/]"; exit 1; }
	@echo "Building probe..."
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=amd64 $(GO) build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(PROBE_BINARY) ./cmd/probe-site
	$(REMOTE_CP) $(BUILD_DIR)/$(PROBE_BINARY) $(REMOTE_DEST)$(REMOTE_PATH)/bin/
	$(REMOTE_SH) "cd $(REMOTE_PATH) && ./bin/$(PROBE_BINARY) '$(URL)' '$(FRAGMENT)'"

digest-remote: ## Email a digest of all currently available boats (ARGS="-since 72h" to catch up)
	$(REMOTE_SH) "cd $(REMOTE_PATH) && ./bin/$(BINARY_NAME) -config $(REMOTE_PATH)/config.json -digest $(ARGS)"

logs: ## View remote logs
	$(REMOTE_SH) "tail -100 $(REMOTE_PATH)/logs/scraper.log"

status: ## Check status on remote server
	@$(REMOTE_SH) "cd $(REMOTE_PATH) && if [ -f boat-finder.pid ]; then PID=\$$(cat boat-finder.pid); if ps -p \$$PID > /dev/null; then echo 'Scraper is running (PID: '\$$PID')'; else echo 'Scraper is not running (stale PID)'; fi; else echo 'Scraper is not running'; fi"

stop: ## Stop the scraper on remote server
	$(REMOTE_SH) "cd $(REMOTE_PATH) && ./stop.sh"

query-remote: ## Run query tool on remote server
	$(REMOTE_SH) "cd $(REMOTE_PATH) && ./bin/$(QUERY_BINARY) $(ARGS)"

db-shell: ## Connect to PostgreSQL on remote server
	$(REMOTE_TTY) "PGPASSWORD=boat_finder_pass psql -U boat_finder -h localhost -d boat_finder"

db-count: ## Show count of listings on remote server
	$(REMOTE_SH) "PGPASSWORD=boat_finder_pass psql -U boat_finder -h localhost -d boat_finder -c 'SELECT COUNT(*) as total, COUNT(*) FILTER (WHERE is_active = true) as active FROM listings;'"

# First install: Liquibase and the database do not exist until later steps.
full-deploy: MIGRATE = 0
full-deploy: deploy install-remote setup-db migrate-remote ## Complete deployment
	@echo ""
	@echo "=========================================="
	@echo "Full deployment complete!"
	@echo "=========================================="
	@echo "You can now:"
	@echo "  - Run scraper: make run-remote"
	@echo "  - View logs: make logs"
