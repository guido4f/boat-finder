.PHONY: build clean deploy deploy-config digest-remote probe-remote install-remote setup-db run test help

# Variables
REMOTE_USER := james
REMOTE_HOST := 192.168.1.20
REMOTE_PATH := /opt/boat-finder
BINARY_NAME := boat-finder
QUERY_BINARY := boat-query
PROBE_BINARY := probe-site
BUILD_DIR := ./build

# Build configuration
GO := go
GOFLAGS := -v
LDFLAGS := -s -w

help: ## Show this help message
	@echo "Boat Finder - Makefile Commands"
	@echo "================================"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

build: clean ## Build binaries for Linux (for remote deployment)
	@echo "Building binaries for Linux..."
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/scraper
	GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(QUERY_BINARY) ./cmd/query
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

deploy: build ## Build and deploy to remote server (leaves the remote config.json alone)
	@echo "Deploying to $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_PATH)..."
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "mkdir -p $(REMOTE_PATH)/{bin,logs,data,db/migrations}"
	scp $(BUILD_DIR)/$(BINARY_NAME) $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_PATH)/bin/
	scp $(BUILD_DIR)/$(QUERY_BINARY) $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_PATH)/bin/
	scp liquibase.properties $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_PATH)/
	scp db/changelog.xml $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_PATH)/db/
	scp db/migrations/*.xml $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_PATH)/db/migrations/
	scp scripts/*.sh $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_PATH)/
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "chmod +x $(REMOTE_PATH)/*.sh $(REMOTE_PATH)/bin/*"
	@echo "Deployment complete!"
	@echo "config.json was left untouched - run 'make deploy-config' if you changed it locally."

deploy-config: ## Overwrite the remote config.json with your local copy (holds SMTP secrets)
	@test -f config.json || { \
		echo "No local config.json - it is gitignored, so the server's copy is the only one."; \
		echo "Edit it in place instead:"; \
		echo "  ssh $(REMOTE_USER)@$(REMOTE_HOST) 'nano $(REMOTE_PATH)/config.json'"; \
		exit 1; \
	}
	@echo "Overwriting $(REMOTE_PATH)/config.json with the local copy..."
	scp config.json $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_PATH)/

install-remote: ## Install database and Liquibase on remote server
	@echo "Installing PostgreSQL and Liquibase on remote server..."
	ssh -t $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && sudo ./install-db.sh"
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && ./install-liquibase.sh"

install-playwright: ## Install Playwright on remote server
	@echo "Installing Playwright drivers on remote server..."
	@echo "Copying Playwright driver and browsers from local cache..."
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "mkdir -p ~/.cache/ms-playwright ~/.cache/ms-playwright-go"
	rsync -az --delete ~/.cache/ms-playwright/ $(REMOTE_USER)@$(REMOTE_HOST):~/.cache/ms-playwright/
	rsync -az --delete ~/.cache/ms-playwright-go/ $(REMOTE_USER)@$(REMOTE_HOST):~/.cache/ms-playwright-go/
	@echo "Playwright installation complete!"

install-playwright-local: ## Install Playwright locally (run this first on dev machine)
	@echo "Installing Playwright drivers locally..."
	go run github.com/playwright-community/playwright-go/cmd/playwright@v0.5200.1 install chromium
	@echo "Local Playwright installation complete!"

setup-db: ## Setup database on remote server
	@echo "Setting up database on remote server..."
	ssh -t $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && sudo ./setup-db.sh"

migrate-remote: ## Run Liquibase migrations on remote server
	@echo "Running database migrations on remote server..."
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && ~/liquibase/liquibase --defaults-file=liquibase.properties update"

run-remote: ## Run the scraper once on remote server
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && ./run.sh -once"

probe-remote: ## Render a URL on the server and report how it can be scraped (URL=... [FRAGMENT=...])
	@test -n "$(URL)" || { echo "usage: make probe-remote URL=https://... [FRAGMENT=/boat-for-sale/]"; exit 1; }
	@echo "Building probe..."
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=amd64 $(GO) build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(PROBE_BINARY) ./cmd/probe-site
	scp $(BUILD_DIR)/$(PROBE_BINARY) $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_PATH)/bin/
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && ./bin/$(PROBE_BINARY) '$(URL)' '$(FRAGMENT)'"

digest-remote: ## Email a digest of all currently available boats (ARGS="-since 72h" to catch up)
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && ./bin/$(BINARY_NAME) -config $(REMOTE_PATH)/config.json -digest $(ARGS)"

logs: ## View remote logs
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "tail -100 $(REMOTE_PATH)/logs/scraper.log"

status: ## Check status on remote server
	@ssh $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && if [ -f boat-finder.pid ]; then PID=\$$(cat boat-finder.pid); if ps -p \$$PID > /dev/null; then echo 'Scraper is running (PID: '\$$PID')'; else echo 'Scraper is not running (stale PID)'; fi; else echo 'Scraper is not running'; fi"

stop: ## Stop the scraper on remote server
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && ./stop.sh"

query-remote: ## Run query tool on remote server
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_PATH) && ./bin/$(QUERY_BINARY) $(ARGS)"

db-shell: ## Connect to PostgreSQL on remote server
	ssh -t $(REMOTE_USER)@$(REMOTE_HOST) "PGPASSWORD=boat_finder_pass psql -U boat_finder -h localhost -d boat_finder"

db-count: ## Show count of listings on remote server
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "PGPASSWORD=boat_finder_pass psql -U boat_finder -h localhost -d boat_finder -c 'SELECT COUNT(*) as total, COUNT(*) FILTER (WHERE is_active = true) as active FROM listings;'"

full-deploy: deploy install-remote setup-db migrate-remote ## Complete deployment
	@echo ""
	@echo "=========================================="
	@echo "Full deployment complete!"
	@echo "=========================================="
	@echo "You can now:"
	@echo "  - Run scraper: make run-remote"
	@echo "  - View logs: make logs"
