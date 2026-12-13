# Convenience targets. Everything here is a one-liner you could type yourself;
# they exist so the exact incantations are written down somewhere.

GOOSE_DIR := ./pkg/db/migration
DB_DSN := host=$(or $(MAPLELANE_DB_HOST),localhost) \
          port=$(or $(MAPLELANE_DB_PORT),5432) \
          user=$(or $(MAPLELANE_DB_USER),$(USER)) \
          dbname=$(or $(MAPLELANE_DB_NAME),maplelane) \
          sslmode=disable

.PHONY: help test vet build run swagger migrate migrate-down createdb dropdb tools

help:
	@grep -E '^[a-z-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

test:   ## Run every test. No database required.
	go test ./...

vet:    ## Static analysis.
	go vet ./...

build:  ## Build the server binary.
	go build -o bin/maplelane .

run:    ## Run the server. Needs a migrated database.
	go run .

swagger: ## Regenerate docs/ from the handler annotations.
	swag init --generalInfo main.go --parseDependency --parseInternal --output docs

migrate: ## Apply migrations.
	goose -dir $(GOOSE_DIR) postgres "$(DB_DSN)" up

migrate-down: ## Roll back the most recent migration.
	goose -dir $(GOOSE_DIR) postgres "$(DB_DSN)" down

createdb: ## Create the database.
	createdb $(or $(MAPLELANE_DB_NAME),maplelane)

dropdb: ## Drop the database. Destroys everything in it.
	dropdb --if-exists $(or $(MAPLELANE_DB_NAME),maplelane)

tools:  ## Install swag and goose.
	go install github.com/swaggo/swag/cmd/swag@v1.16.4
	go install github.com/pressly/goose/v3/cmd/goose@latest
