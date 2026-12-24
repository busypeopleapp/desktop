# BusyPeople desktop: the Go shell (Wails 3) and its frontend (frontend/,
# pnpm). Run `make help` for the targets.

.DEFAULT_GOAL := help
FRONTEND := frontend

## help: lists the targets
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  /'

## deps: installs the Go modules and the frontend's packages, and the git hooks
deps: install-hooks
	@go mod download
	@cd $(FRONTEND) && pnpm install --frozen-lockfile

## install-hooks: points git to the repository's hooks (.git-templates/hooks)
install-hooks:
	@git config core.hooksPath .git-templates/hooks

## generate: generates the frontend's bindings of the Go services and compiles its translations
generate:
	@mkdir -p $(FRONTEND)/dist && touch $(FRONTEND)/dist/.keep
	@wails3 generate bindings -clean=true -ts -i ./cmd/busypeople
	@cd $(FRONTEND) && pnpm generate

## update-locales: extracts the frontend's texts and merges them into its catalogs (needs gettext)
update-locales:
	@cd $(FRONTEND) && pnpm update-locales

## lint: every check below, as the CI runs them
lint: check-generated license-check go-lint frontend-lint

## check-generated: fails when a generated file is tracked by git
check-generated:
	@echo ">> Checking that no generated file is tracked"
	@if git ls-files --error-unmatch $(FRONTEND)/bindings $(FRONTEND)/src/generated >/dev/null 2>&1; then \
		echo "⚠️  Generated files are tracked, untrack them: git rm -r --cached $(FRONTEND)/bindings $(FRONTEND)/src/generated"; \
		exit 1; \
	fi

## license-check: fails on a dependency, Go or frontend, whose license BusyPeople may not ship
license-check:
	@echo ">> Checking the Go modules' licenses"
	@go tool go-licenses check ./cmd/busypeople --disallowed_types=forbidden,restricted,unknown \
		--logtostderr=false --stderrthreshold=ERROR
	@cd $(FRONTEND) && pnpm --silent license-check

## go-lint: formats and lints the Go code, checks the modules are tidy
go-lint: generate
	@go fmt ./...
	@go tool golangci-lint fmt -c configs/golangci.yaml ./...
	@go mod tidy -diff
	@go tool golangci-lint run -c configs/golangci.yaml ./...

## frontend-lint: lints and type-checks the frontend
frontend-lint: generate
	@cd $(FRONTEND) && pnpm lint && pnpm type-check

## test: runs the Go tests
test:
	@go test -race ./internal/... ./cmd/...

## build: builds the app (bin/BusyPeople) and its macOS bundle (bin/BusyPeople.app)
# The page is built here, every time: Wails' Taskfile decides its frontend is
# up to date from a checksum that misses the changes of frontend/src, and
# would embed an old page. The devtools tag keeps the developer console
# (Window menu) in the production build.
build: generate
	@cd $(FRONTEND) && pnpm run build
	@wails3 task darwin:build EXTRA_TAGS=devtools
	@wails3 task darwin:create:app:bundle

## dev: runs the app with the frontend's hot reload (signs in through a loopback server)
dev:
	@wails3 dev -config ./build/config.yml

.PHONY: help deps install-hooks generate update-locales lint check-generated license-check \
	go-lint frontend-lint test build dev
