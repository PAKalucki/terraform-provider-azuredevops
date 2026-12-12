TEST?=./azuredevops/internal/acceptancetests
TESTTIMEOUT?=120m
TESTTAGS?=all

ifeq ($(GOPATH),)
	GOPATH:=$(shell go env GOPATH)
endif

.EXPORT_ALL_VARIABLES:
  TF_SCHEMA_PANIC_ON_ERROR=1
  GO111MODULE=on

default: build

tools:
	@echo "==> installing required tooling..."
	go install github.com/client9/misspell/cmd/misspell@latest
	go install github.com/bflad/tfproviderdocs@latest
	go install github.com/katbyte/terrafmt@v0.5.7
	go install mvdan.cc/gofumpt@latest
	curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b "$(GOPATH)/bin" v2.12.0

build: fmtcheck
	go build -o ./bin/terraform-provider-azuredevops .

fmt:
	@echo "==> Fixing source code with gofmt..."
	@echo "# This logic should match the search logic in scripts/gofmtcheck.sh"
	find . -name '*.go' | grep -v vendor | xargs gofmt -s -w

fumpt:
	@echo "==> Fixing source code with Gofumpt..."
	# This logic should match the search logic in scripts/gofmtcheck.sh
	find . -name '*.go' | grep -v vendor | xargs gofumpt -s -w

fmtcheck:
	@sh -c "'$(CURDIR)/scripts/gofmtcheck.sh'"

terrafmt:
	@echo "==> Fixing acceptance test terraform blocks code with terrafmt..."
	@if command -v terrafmt; \
		then (find azuredevops | egrep "_test.go" | sort | while read f; do terrafmt fmt -f $$f; done) \
		else (find azuredevops | egrep "_test.go" | sort | while read f; do $(GOPATH)/bin/terrafmt fmt -f $$f; done); \
	  fi
	@echo "==> Fixing website terraform blocks code with terrafmt..."
	@if command -v terrafmt; \
		then (find . | egrep html.markdown | sort | while read f; do terrafmt fmt $$f; done); \
		else (find . | egrep html.markdown | sort | while read f; do $(GOPATH)/bin/terrafmt fmt $$f; done); \
	  fi

terrafmt-check:
	./scripts/terrafmt.sh

lint:
	@echo "==> Checking source code against linters..."
	golangci-lint run ./...

test: fmtcheck
	go test -tags all -skip '^TestAcc' ./...

coverage: fmtcheck
	mkdir -p bin
	go test -count=1 -tags all -skip '^TestAcc' -covermode=set -coverpkg=./azuredevops/... -coverprofile=bin/all.cover ./...
	python3 scripts/coverage.py

test-workload-identity: fmtcheck
	go test -tags resource_serviceendpoint_workload_identity ./...

testacc: fmtcheck
	@echo "==> Sourcing .env file if available"
	if [ -f .env ]; then set -o allexport; . ./.env; set +o allexport; fi; \
	TF_ACC=1 go test -tags "$(TESTTAGS)" $(TEST) -v $(TESTARGS) -timeout $(TESTTIMEOUT)

test-compile:
	@if [ "$(TEST)" = "./..." ]; then \
		echo "ERROR: Set TEST to a specific package. For example,"; \
		echo "  make test-compile TEST=./azuredevops/internal/acceptancetests"; \
		exit 1; \
	fi
	mkdir -p bin
	go test -c -tags "$(TESTTAGS)" -o ./bin/acceptance.test $(TEST) $(TESTARGS)

depscheck:
	@echo "==> Checking source code with go mod tidy..."
	@go mod tidy
	@git diff --exit-code -- go.mod go.sum || \
		(echo; echo "Unexpected difference in go.mod/go.sum files. Run 'go mod tidy' command or revert any go.mod/go.sum changes and commit."; exit 1)
	@echo "==> Checking source code with go mod vendor..."
	@go mod vendor
	@git diff --compact-summary --exit-code -- vendor || \
		(echo; echo "Unexpected difference in vendor/ directory. Run 'go mod vendor' command or revert any go.mod/go.sum/vendor changes and commit."; exit 1)

vet:
	go vet ./...

ci: depscheck lint coverage terrafmt-check

website-lint:
	@echo "==> Checking website against linters..."
	@misspell -error -source=text website/
	@echo "==> Checking documentation for errors..."
	@tfproviderdocs check -provider-name=azuredevops

scaffold-website:
	./scripts/scaffold-website.sh

.PHONY: default tools build fmt fumpt fmtcheck terrafmt terrafmt-check lint test coverage test-workload-identity testacc test-compile depscheck vet ci website-lint scaffold-website
