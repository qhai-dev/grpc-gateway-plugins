#!/usr/bin/env bash
# Regenerate examples/bookstore/gen from the protos in examples/bookstore/proto.
#
# Requires protoc. The plugin is built from this repository, so the example
# always reflects the current generator.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../.." && pwd)"

# protoc on Windows does not understand MSYS paths.
winpath() {
  if command -v cygpath >/dev/null 2>&1; then
    cygpath -w "$1"
  else
    printf '%s' "$1"
  fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
plugin="$tmp/protoc-gen-grpc-gateway-typescript"
(cd "$root/protoc-gen-grpc-gateway-typescript" && go build -o "$plugin" ./cmd/protoc-gen-grpc-gateway-typescript)

protoc_include="${PROTOC_INCLUDE:-}"
if [ -z "$protoc_include" ]; then
  protoc_include="$(dirname "$(dirname "$(command -v protoc)")")/include"
fi

api_include="$root/third_party/protoc-gen-grpc-gateway-ts/integration_tests"

rm -rf "$here/gen"
mkdir -p "$here/gen"

protoc \
  -I "$(winpath "$here/proto")" \
  -I "$(winpath "$protoc_include")" \
  -I "$(winpath "$api_include")" \
  --plugin=protoc-gen-ts="$(winpath "$plugin")" \
  --ts_out=import_extension=.js:"$(winpath "$here/gen")" \
  common/v1/money.proto \
  bookstore/v1/types.proto \
  bookstore/v1/bookstore.proto \
  bookstore/v1/admin.proto

echo "generated $here/gen"
