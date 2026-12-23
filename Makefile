# Build, generate, and test the MotherDuck Pulumi provider.
#
# Independent targets are safe to run in parallel, for example "make -j4 sdks".

PACK      := motherduck
MODULE    := github.com/motherduckdb/pulumi-$(PACK)
ROOT      := $(CURDIR)
VERSION   ?= $(shell cat VERSION)
CODEGEN   := bin/pulumi-tfgen-$(PACK)
PLUGIN    := bin/pulumi-resource-$(PACK)
SCHEMA    := provider/cmd/pulumi-resource-$(PACK)/schema.json
LDFLAGS   := -X $(MODULE)/provider/pkg/version.Version=$(VERSION)
GO_SRC    := $(shell find provider -name '*.go') provider/go.mod provider/shim/go.mod VERSION
SDK_LANGS := nodejs python go dotnet java

# Keep plugins used by code generation out of the user's Pulumi home.
export PULUMI_HOME := $(ROOT)/.pulumi
export PULUMI_SKIP_UPDATE_CHECK := 1
# The embedded DuckDB client needs cgo.
export CGO_ENABLED := 1

.PHONY: help build schema generate sdks plugin check-generated lint lint_fix test \
	test_examples test_docs test_live package clean \
	$(addprefix generate_,$(SDK_LANGS)) $(addprefix build_,$(SDK_LANGS))

help:
	@echo "make build            Build the plugin and compile every SDK"
	@echo "make generate         Regenerate the schema and all SDKs (commit the result)"
	@echo "make check-generated  Fail when the committed schema or SDKs are stale"
	@echo "make lint             Run golangci-lint"
	@echo "make test             Run the provider contract tests"
	@echo "make test_examples    Preview every example against the local build, no credentials"
	@echo "make test_docs        Preview the programs in docs/guides and check links, no credentials"
	@echo "make test_live        Run the lifecycle test against MotherDuck, needs MOTHERDUCK_TOKEN"
	@echo "make package          Package the plugin for this platform into dist/"

build: plugin sdks

$(CODEGEN): $(GO_SRC)
	cd provider && go build -ldflags "$(LDFLAGS)" -o $(ROOT)/$@ ./cmd/pulumi-tfgen-$(PACK)

schema: $(CODEGEN)
	$(ROOT)/$(CODEGEN) schema --out provider/cmd/pulumi-resource-$(PACK)

$(SCHEMA):
	$(MAKE) schema

plugin: $(PLUGIN)
$(PLUGIN): $(GO_SRC) $(SCHEMA)
	cd provider && go build -trimpath -ldflags "-s -w $(LDFLAGS)" -o $(ROOT)/$@ ./cmd/pulumi-resource-$(PACK)

generate: schema
	$(MAKE) -j5 $(addprefix generate_,$(SDK_LANGS))
	python3 scripts/registry-page.py

$(addprefix generate_,$(SDK_LANGS)): generate_%: $(CODEGEN)
	$(ROOT)/$(CODEGEN) $* --out sdk/$*/
	@if [ "$*" = python ]; then cp README.md sdk/python/README.md; fi
	@if [ "$*" = dotnet ]; then \
		echo "$(VERSION)" > sdk/dotnet/version.txt; \
		cp docs/assets/logo.png sdk/dotnet/logo.png; fi
	@if [ "$*" = java ]; then python3 scripts/java-metadata.py sdk/java/build.gradle; fi

check-generated: generate
	@if [ -n "$$(git status --porcelain -- sdk provider/cmd docs/_index.md)" ]; then \
		git status --short -- sdk provider/cmd docs/_index.md; \
		echo "Generated files are stale. Run 'make generate' and commit the result." >&2; exit 1; fi

sdks: $(addprefix build_,$(SDK_LANGS))

build_nodejs:
	cd sdk/nodejs && npm install --no-audit --no-fund --no-package-lock && npm run build
	cp README.md LICENSE sdk/nodejs/package.json sdk/nodejs/bin/

build_python:
	rm -rf sdk/python/dist
	cd sdk/python && python3 -m venv venv && ./venv/bin/pip install -q build==1.6.1 && ./venv/bin/python -m build -q .

build_go:
	cd sdk && go build ./...

build_dotnet:
	echo "$(VERSION)" > sdk/dotnet/version.txt
	cd sdk/dotnet && dotnet build -c Release -nologo -v quiet --disable-build-servers

# Installs into a repository inside the checkout, not into ~/.m2.
build_java:
	cd sdk/java && PACKAGE_VERSION="$(VERSION)" gradle --no-daemon --quiet \
		-Dmaven.repo.local="$(ROOT)/sdk/java/build/repository" publishToMavenLocal

lint:
	cd provider && golangci-lint run -c ../.golangci.yml ./...

lint_fix:
	cd provider && golangci-lint run -c ../.golangci.yml --fix ./...

test: $(SCHEMA)
	cd provider && go test ./...

test_examples: plugin
	./scripts/test-examples.sh

test_docs: plugin
	./scripts/test-docs.sh

test_live: plugin
	./scripts/test-live.sh

package:
	VERSION=$(VERSION) ./scripts/package-plugin.sh

clean:
	rm -rf bin dist .pulumi test-results sdk/nodejs/bin sdk/nodejs/node_modules \
		sdk/python/dist sdk/python/venv sdk/dotnet/bin sdk/dotnet/obj \
		sdk/java/build sdk/java/.gradle
