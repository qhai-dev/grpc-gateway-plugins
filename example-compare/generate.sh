#!/usr/bin/env bash
# Regenerate both outputs from proto/compare/v1/widget.proto.
#
# Requires protoc, Go, and network access for the upstream clone.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# This repository's plugin, built from the working tree.
(cd "$root/protoc-gen-grpc-gateway-typescript" &&
  go build -o "$work/protoc-gen-grpc-gateway-typescript" ./cmd/protoc-gen-grpc-gateway-typescript)

# Upstream, pinned to the commit this comparison was made against.
git clone --quiet https://github.com/grpc-ecosystem/protoc-gen-grpc-gateway-ts "$work/upstream"
(cd "$work/upstream" &&
  git checkout --quiet 36143bb &&
  go build -o "$work/protoc-gen-grpc-gateway-ts" .)

protoc -I "$here/proto" -I "$root/_protodeps" \
  --plugin=protoc-gen-grpc-gateway-typescript="$work/protoc-gen-grpc-gateway-typescript" \
  --grpc-gateway-typescript_out="$here/protoc-gen-grpc-gateway-typescript" \
  compare/v1/widget.proto

protoc -I "$here/proto" -I "$root/_protodeps" \
  --plugin=protoc-gen-grpc-gateway-ts="$work/protoc-gen-grpc-gateway-ts" \
  --grpc-gateway-ts_out="$here/protoc-gen-grpc-gateway-ts" \
  compare/v1/widget.proto

# Upstream's shared fetch runtime is boilerplate, not proto-derived; the
# .gitignore keeps it out of the comparison.
echo "generated:"
echo "  $here/protoc-gen-grpc-gateway-typescript/compare/v1/widget_type.ts"
echo "  $here/protoc-gen-grpc-gateway-ts/compare/v1/widget.pb.ts"
