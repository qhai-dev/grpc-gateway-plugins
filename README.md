# Protobuf → TypeScript types

One protoc plugin that turns protobuf messages and enums into TypeScript type
declarations shaped like the JSON the gateway actually sends.

```sh
protoc \
  --plugin=protoc-gen-ts=./protoc-gen-grpc-gateway-typescript \
  -I proto -I path/to/google/api \
  --ts_out=import_extension=.js:gen \
  user/v1/user.proto
```

`user/v1/user.proto` → `gen/user/v1/user_type.ts`. No runtime, no HTTP client, no
generated framework code: one file of `export type` declarations per proto.

## Why types only

Generated clients age badly: they pin a transport (fetch, axios), a data layer
(React Query), and an opinion about streaming, all inside generated files that
are painful to regenerate and impossible to patch. The one thing that genuinely
must be generated is the wire contract — field names, `json_name` handling,
64-bit integers as strings, `bytes` as base64, well-known types inlined, enums
as string unions.

So this repository generates the types and nothing else. A client, when needed,
should not be *generated* against a transport. It should be *generated* against
an interface the application implements — the model that
[connect-es](https://github.com/connectrpc/connect-es) and similar tools use:

```ts
export interface HttpRequest {
  method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  path: string;                       // already encoded, query string included
  body?: unknown;
  headers?: Record<string, string>;
  signal?: AbortSignal;
}

export interface HttpClient {
  request<T>(req: HttpRequest): Promise<T>;
  stream?<T>(req: HttpRequest): AsyncIterable<T>;   // server streaming
}
```

A generated service class would take this interface in its constructor, so the
application brings its own transport (fetch, axios, a test double, an
interceptor chain) and generated code stays transport-agnostic and
dependency-free. **This client is a design direction, not yet implemented** —
today the plugin emits types only.

## What the output looks like

```proto
message GetUserRequest {
  string id = 1;
  google.protobuf.Timestamp created_at = 2;
  bytes avatar = 3;
  map<int64, string> labels = 4;
  oneof contact { string email = 5; string phone = 6; }
}
```

```ts
export type GetUserRequest = {
  id?: string;
  createdAt?: string;
  avatar?: string;
  labels?: Record<string, string>;
  email?: string;
  phone?: string;
};
```

Every singular field is optional: in the JSON form this SDK speaks, an unset
scalar and a zero scalar are both absent. That is what lets a caller build a
partial request, and it makes `0`, `false` and `""` distinguishable from "not
set". A oneof becomes a union with `?: never` on the other arms (unless
`oneof_style=flat`).

## Options

Contract options (all plugins implementations of the contract accept these):

| Option | Default | Meaning |
| --- | --- | --- |
| `types_suffix` | `_type.ts` | output suffix |
| `import_extension` | (empty) | extension appended to relative imports |
| `use_proto_names` | `false` | emit proto field names instead of `json_name` |
| `empty_files` | `emit` | `emit` a header-only file, or `skip` |
| `long_type` | `string` | `string` or `number` for 64-bit integers |
| `nested_name_separator` | `_` | `Outer_Inner` separator |
| `M<proto>=<module>` | none | map an external proto to a module specifier |

Plugin-specific options for `protoc-gen-grpc-gateway-typescript`:

| Option | Default | Meaning |
| --- | --- | --- |
| `enum_style` | `union` | `union`, `const` or `enum` |
| `oneof_style` | `union` | `union` or `flat` |
| `emit_comments` | `true` | render proto leading comments as JSDoc |

Field names default to `json_name` because that is what protojson sends;
`use_proto_names` is for gateways configured with `OrigName` or
`EmitUnpopulated`-style custom marshalers. See [`CONTRACT.md`](CONTRACT.md) for
the full mapping table, import rules and the injectivity requirement on
generated type names.

## Verify

```sh
make test       # Go unit tests: golden files, protocol, parameters
make typecheck  # build the plugin, run protoc, compile the output with tsc --strict
make all
```

`make typecheck` compiles the emitted `.ts` with `strict`,
`exactOptionalPropertyTypes`, `noUncheckedIndexedAccess`,
`verbatimModuleSyntax` and `module: NodeNext` — the generated code is required
to pass a strict compile, with no `@ts-nocheck`.

`protoc-gen-grpc-gateway-typescript/testdata/fixture.pb` is a checked-in
descriptor set, so unit tests do not need `protoc`.

## Layout

```
.
├── CONTRACT.md                          # the naming/type/import rules the plugin implements
├── Makefile                             # test + typecheck
├── _protodeps/google/api/               # annotations.proto and http.proto for protoc
├── docs/
│   ├── 差异对比.md                       # comparison with upstream, with fix status
│   ├── protoc-gen-grpc-gateway-ts-architecture.html
│   └── archive/                         # docs for the retired three-plugin design
├── example-compare/                     # one proto, two generators, outputs committed
├── protoc-gen-grpc-gateway-typescript/  # the plugin
└── third_party/
    ├── protoc-gen-grpc-gateway-ts/      # upstream, vendored for reading and diffing
    └── protoc-gen-typescript-http/      # kratos's TypeScript HTTP generator, vendored
```

Each Go module in the repository builds on its own; there is no workspace file.

## History

This repository used to hold three plugins — types, axios, and React Query
hooks. The latter two were removed on 2026-12-12: generating a client means
baking a transport and a data layer into generated code, which is exactly what
the `HttpClient` interface above is meant to avoid. Their design documents are
kept in [`docs/archive/`](docs/archive/) for reference.

## Reference material

- [`third_party/protoc-gen-grpc-gateway-ts`](third_party/protoc-gen-grpc-gateway-ts/)
  — grpc-ecosystem's plugin, vendored at the commit the comparison targets.
- [`third_party/protoc-gen-typescript-http`](third_party/protoc-gen-typescript-http/)
  — go-kratos's TypeScript HTTP generator, vendored for the same reason.
- [`docs/protoc-gen-grpc-gateway-ts-architecture.html`](docs/protoc-gen-grpc-gateway-ts-architecture.html)
  — architecture walkthrough of the vendored grpc-ecosystem plugin.
