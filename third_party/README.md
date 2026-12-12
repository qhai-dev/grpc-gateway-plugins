# third_party

Vendored source, kept unmodified so it can be read and diffed against our
generators.

## protoc-gen-grpc-gateway-ts

- Upstream: <https://github.com/grpc-ecosystem/protoc-gen-grpc-gateway-ts>
- Commit: `36143bb` (2022-06-22), the version the comparison targets
- License: Apache-2.0, see `protoc-gen-grpc-gateway-ts/LICENSE`
- Copied as a working tree without `.git`. It is neither a git submodule nor a
  member of `go.work`, so build it with `GOWORK=off go build ./...` from its own
  directory.

The committed outputs in `example-compare/` were generated with this version.
