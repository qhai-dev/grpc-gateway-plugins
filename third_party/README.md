# third_party

Vendored source, kept unmodified so it can be read and diffed against our
generators. Neither directory is a git submodule and neither is part of any Go
workspace; each has its own `go.mod` and builds with `GOWORK=off go build ./...`
from its own directory.

## protoc-gen-grpc-gateway-ts

- Upstream: <https://github.com/grpc-ecosystem/protoc-gen-grpc-gateway-ts>
- Commit: `36143bb` (2022-06-22), the version the comparison targets
- License: Apache-2.0, see `protoc-gen-grpc-gateway-ts/LICENSE`
- Copied as a working tree without `.git`.

On 2026-12-12 the committed side-by-side outputs were removed; regenerate them
with the pinned upstream commit if needed.
Its architecture is written up in
[`../docs/protoc-gen-grpc-gateway-ts-architecture.html`](../docs/protoc-gen-grpc-gateway-ts-architecture.html).

## protoc-gen-typescript-http

- Upstream: <https://github.com/go-kratos/protoc-gen-typescript-http>
- Commit: `7cb5d90103c2915f175ee36525167b707b7e72bf` (2026-05-26)
- License: MIT, see `protoc-gen-typescript-http/LICENSE` (copyright Einride AB)
- Copied as a working tree without `.git`.

Kratos's generator, vendored as a reference for its HTTP-client output shape.
It emits a single `.ts` per proto containing types plus a transport (based on
the WHATWG `fetch` API), which is the model this repository deliberately parts
with: here the types are generated and the transport is an application-supplied
`HttpClient` interface.
