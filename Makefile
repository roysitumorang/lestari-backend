PROJECTNAME=lestari
GOBASE=$(shell pwd)
MODULE=github.com/roysitumorang/lestari-backend
# the port of APP_ADDR in .env (":8080", "127.0.0.1:8080" or "8080"); 8080 when it is not set (expanded once by make: a
# backtick value would nest inside the recipes' own backticks)
PORT_HTTP:=$(or $(shell sed -n 's/^APP_ADDR=//p' .env 2>/dev/null | tail -n 1 | tr -d "\"'\r " | sed 's/^.*://'),8080)
PORT_PPROF:=$(shell sed -n 's/^PORT_PROFILE=//p' .env 2>/dev/null | tail -n 1 | tr -d '"\r ')

TEST_DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/lestari_test?sslmode=disable

.PHONY: build debug release run stop doc upgrade-dependencies profile migration migration-status \
	format migrate seed routes test test-integration lint docker

# make build|run [debug|release]
# - debug, the default: race detector, and no optimisations, for a debugger
# - release: stripped, without local paths, optimised with default.pgo if there
#   is one. It needs a CPU with x86-64-v3: Intel since 2013, AMD since 2015.
# Both use CGO, so they need a C compiler to build and glibc to run.
LDFLAGS=-X $(MODULE)/config.AppName=$(PROJECTNAME) \
	-X $(MODULE)/config.Commit=$(shell git rev-list -1 HEAD) \
	-X $(MODULE)/config.Build=$(shell date +%FT%T%:z)

ifneq ($(filter release,$(MAKECMDGOALS)),)
BUILD=CGO_ENABLED=1 GOOS=linux GOARCH=amd64 GOAMD64=v3 go build -trimpath -buildmode=pie -pgo=auto -ldflags "-s -w $(LDFLAGS)"
else
BUILD=CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -race -pgo=off -gcflags "all=-N -l" -ldflags "$(LDFLAGS)"
endif

build:
	@$(BUILD) -o $(PROJECTNAME)

debug release: build
	@:

run: build stop
	@-nohup $(GOBASE)/$(PROJECTNAME) run > /dev/null 2>&1 & echo " > $(PROJECTNAME) is available at port $(PORT_HTTP) and PID $$!"

# SIGTERM, then wait (at most 30 s, more than the 15 s the server takes at most) for the running requests to
# finish and the process to exit, so `make run` can take the port again
stop:
	@-pids=$$(lsof -t -i :$(PORT_HTTP) -s TCP:LISTEN); \
	if [ -n "$$pids" ]; then \
		kill $$pids; \
		for i in $$(seq 1 60); do kill -0 $$pids 2>/dev/null || break; sleep 0.5; done; \
		echo " > stopped PID $$pids"; \
	fi

doc:
	@echo Starting swagger generating
	@swag fmt -d ./ --exclude ./docs && swag init -g main.go --parseInternal

upgrade-dependencies:
	@echo Upgrading dependencies
	@go get -u ./... && go mod tidy

profile:
	@if [ -z "$(PORT_PPROF)" ]; then echo " > PORT_PROFILE isn't set in .env"; exit 1; fi
	@curl -f -o default.pgo "http://127.0.0.1:$(PORT_PPROF)/debug/pprof/profile?seconds=30"

# make migration name=add_language_to_users
# creates an empty migration; the name says what it does
export name
migration:
	@go run . migration new "$$name"

# lists the migrations, and whether each one ran
migration-status:
	@go run . migration status

# ---------- only in Lestari ----------

format:
	@find . -name "*.go" -not -path "./.git/*" | xargs gofmt -s -d -w

migrate: build
	@$(GOBASE)/$(PROJECTNAME) migration run

seed: build
	@$(GOBASE)/$(PROJECTNAME) seed

routes: build
	@$(GOBASE)/$(PROJECTNAME) routes

test:
	@go test ./...

test-integration:
	@ENV=production TEST_DATABASE_URL=$(TEST_DATABASE_URL) go test -count=1 ./...

lint:
	@staticcheck ./... && golangci-lint run ./...

docker:
	@docker compose up --build
