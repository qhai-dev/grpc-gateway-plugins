# Build and check the types generator.
#
# The module has its own unit tests (`make test`); what the unit tests do not
# cover is whether the emitted TypeScript actually compiles under a strict
# compiler, which is what `make typecheck` adds: build the plugin, run it over
# the fixture protos with protoc, and compile the result with tsc.

GO ?= go
PROTOC ?= protoc
NPM ?= npm

PLUGIN := protoc-gen-grpc-gateway-typescript
MODULE := $(PLUGIN)

PROTO_DIR := $(MODULE)/testdata/proto
PROTODEPS := _protodeps
PROTOC_INCLUDE ?= /usr/include

WORK := .verify
BIN := $(WORK)/bin
GEN := $(WORK)/generated
DEPS := $(WORK)/deps

FIXTURES := user/v1/user.proto common/v1/address.proto

.PHONY: all test build generate typecheck clean

all: test typecheck

test:
	cd $(MODULE) && $(GO) test ./...

build:
	@mkdir -p $(BIN)
	cd $(MODULE) && $(GO) build -o $(CURDIR)/$(BIN)/$(PLUGIN) ./cmd/$(PLUGIN)

generate: build
	@rm -rf $(GEN) && mkdir -p $(GEN)
	$(PROTOC) \
		-I $(PROTO_DIR) -I $(PROTODEPS) -I $(PROTOC_INCLUDE) \
		--plugin=protoc-gen-ts=$(CURDIR)/$(BIN)/$(PLUGIN) \
		--ts_out=import_extension=.js:$(GEN) \
		$(FIXTURES)

typecheck: generate
	@mkdir -p $(DEPS)
	@cd $(DEPS) && [ -x node_modules/.bin/tsc ] || $(NPM) install --silent --no-save \
		typescript@5.7.3
	@cp -r $(DEPS)/node_modules $(GEN)/node_modules
	@printf '%s\n' '{ "type": "module", "private": true }' > $(GEN)/package.json
	@printf '%s\n' \
		'{' \
		'  "compilerOptions": {' \
		'    "strict": true,' \
		'    "exactOptionalPropertyTypes": true,' \
		'    "noUncheckedIndexedAccess": true,' \
		'    "verbatimModuleSyntax": true,' \
		'    "module": "NodeNext",' \
		'    "moduleResolution": "NodeNext",' \
		'    "target": "ES2022",' \
		'    "noEmit": true,' \
		'    "skipLibCheck": true' \
		'  },' \
		'  "include": ["**/*.ts"]' \
		'}' > $(GEN)/tsconfig.json
	@cd $(GEN) && $(CURDIR)/$(DEPS)/node_modules/.bin/tsc -p tsconfig.json
	@echo "tsc: OK"

clean:
	@rm -rf $(WORK)
