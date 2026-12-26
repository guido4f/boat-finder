# Boat Finder is built and run on this machine: the checkout is the source,
# APP_DIR is the live install used by cron.
APP_DIR ?= /opt/boat-finder
MIGRATE ?= 1

BUILD_DIR := ./build
BUNDLE_DIR := $(BUILD_DIR)/bundle
LIQUIBASE := $(HOME)/liquibase/liquibase
PSQL := PGPASSWORD=boat_finder_pass psql -U boat_finder -h localhost -d boat_finder

GO := go
VERSION := 1.0.0+$(shell git describe --always --dirty 2>/dev/null || echo unknown)
LDFLAGS := -s -w -X main.version=$(VERSION)

export APP_DIR MIGRATE

# Every target is a command, not a file (the repo contains a file named "status").
.PHONY: help build test clean bundle deploy check rollback full-deploy create-dir \
	install-deps install-playwright setup-db migrate run digest probe query \
	logs status stop db-shell db-count install-web web-logs

# full-deploy relies on its steps running in order.
.NOTPARALLEL:

help: ## Show this help message
	@echo "Boat Finder - Makefile Commands"
	@echo "================================"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

build: clean ## Build the binaries into ./build
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/boat-finder ./cmd/scraper
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/boat-query ./cmd/query
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/boat-web ./cmd/web

test: ## Run the tests
	$(GO) test ./...

clean: ## Remove build artifacts
	@rm -rf $(BUILD_DIR)

bundle: build ## Assemble what will be installed in ./build/bundle, without installing it
	@mkdir -p $(BUNDLE_DIR)/bin $(BUNDLE_DIR)/db/migrations $(BUNDLE_DIR)/scripts
	@cp $(BUILD_DIR)/boat-finder $(BUILD_DIR)/boat-query $(BUILD_DIR)/boat-web $(BUNDLE_DIR)/bin/
	@cp db/changelog.xml $(BUNDLE_DIR)/db/
	@cp db/migrations/*.xml $(BUNDLE_DIR)/db/migrations/
	@cp scripts/*.sh $(BUNDLE_DIR)/scripts/
	@cp liquibase.properties config.example.json $(BUNDLE_DIR)/
	@cd $(BUNDLE_DIR) && find . -type f ! -name SHA256SUMS -exec sha256sum {} + > SHA256SUMS

deploy: bundle ## Build, migrate and install into APP_DIR (leaves config.json alone)
	@bash $(BUNDLE_DIR)/scripts/install-bundle.sh

check: ## Show what is installed and whether it is ready to run
	@bash scripts/check.sh

rollback: ## Swap back to the previously deployed binaries
	@bash scripts/install-bundle.sh --rollback

full-deploy: create-dir install-deps setup-db install-playwright deploy install-web ## Set up a new machine from scratch
	@echo "Setup complete. Create $(APP_DIR)/config.json if needed, then: make run"

create-dir: ## Create APP_DIR, owned by you (sudo)
	bash scripts/create-install-dir.sh

install-deps: ## Install PostgreSQL (sudo) and Liquibase
	sudo bash scripts/install-db.sh
	bash scripts/install-liquibase.sh

install-playwright: ## Install the Playwright driver and Chromium for this user
	$(GO) run github.com/playwright-community/playwright-go/cmd/playwright install chromium

setup-db: ## Create the database and user (sudo)
	sudo bash scripts/setup-db.sh

migrate: ## Run Liquibase migrations already installed in APP_DIR
	cd $(APP_DIR) && $(LIQUIBASE) --defaults-file=liquibase.properties update

run: ## Scrape once now, emailing any new matches
	cd $(APP_DIR) && ./run.sh -once

digest: ## Email a digest of all currently available boats (ARGS="-since 72h" to catch up)
	cd $(APP_DIR) && ./bin/boat-finder -config config.json -digest $(ARGS)

query: ## Query the listings (ARGS="-manufacturer Moody -max-price 60000")
	@cd $(APP_DIR) && ./bin/boat-query $(ARGS)

probe: ## Render a URL and report how it can be scraped (URL=... [FRAGMENT=...])
	@test -n "$(URL)" || { echo "usage: make probe URL=https://... [FRAGMENT=/boat-for-sale/]"; exit 1; }
	@mkdir -p $(BUILD_DIR)
	$(GO) build -o $(BUILD_DIR)/probe-site ./cmd/probe-site
	cd $(BUILD_DIR) && ./probe-site '$(URL)' '$(FRAGMENT)'

logs: ## Show the last 100 log lines
	@tail -n 100 $(APP_DIR)/logs/scraper.log

status: ## Show whether a scrape is running
	@pgrep -x -a boat-finder || echo "Scraper is not running"

stop: ## Stop a running scrape
	@bash scripts/stop.sh

install-web: ## Run the search website as a service (WEB_ADDR=0.0.0.0:8090)
	@bash scripts/install-web.sh

web-logs: ## Show the website's status and recent log
	@systemctl --user status boat-finder-web --no-pager

db-shell: ## Open a PostgreSQL shell
	@$(PSQL)

db-count: ## Show listing counts
	@$(PSQL) -c 'SELECT COUNT(*) AS total, COUNT(*) FILTER (WHERE is_active) AS active FROM listings;'
