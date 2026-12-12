# protoc-gen-grpc-gateway-typescript

Generates TypeScript types from protobuf messages and enums.

Emits `<base>_type.ts` for each proto in `file_to_generate`, where `<base>` is the
proto path without `.proto`: `user/v1/user.proto` → `user/v1/user_type.ts`.

This plugin implements the types contract in [`../CONTRACT.md`](../CONTRACT.md).
Well-known types are inlined as TypeScript primitives, and `google/protobuf/*`
is never generated, even when Buf runs with `include_imports`.

## Build

```sh
go build -o bin/protoc-gen-grpc-gateway-typescript ./cmd/protoc-gen-grpc-gateway-typescript
```

## Use with protoc

```sh
protoc \
  --plugin=protoc-gen-ts=bin/protoc-gen-grpc-gateway-typescript \
  -I proto -I path/to/google/api \
  --ts_out=import_extension=.js:gen \
  user/v1/user.proto
```

Protos do not need `option go_package`; the plugin synthesizes an internal
mapping, so it works in projects that have no Go code.

## Example

```proto
message GetUserRequest {
  string id = 1;
}
```

```ts
export type GetUserRequest = {
  id?: string;
};
```

Every singular field is optional: in the JSON form this SDK speaks, an unset
scalar and a zero scalar are both absent. That is what lets a caller build a
partial request, and it makes `0`, `false` and `""` distinguishable from "not
set".

## Options

| Option | Default | Meaning |
| --- | --- | --- |
| `types_suffix` | `_type.ts` | output suffix |
| `import_extension` | (empty) | extension appended to relative imports |
| `use_proto_names` | `false` | emit proto field names instead of `json_name` |
| `long_type` | `string` | `string` or `number` for 64-bit integers |
| `nested_name_separator` | `_` | `Outer_Inner` separator |
| `enum_style` | `union` | `union`, `const` or `enum` |
| `oneof_style` | `union` | `union` or `flat` |
| `emit_comments` | `true` | render proto leading comments as JSDoc |
| `M<proto>=<module>` | none | map an external proto to a module specifier |

Plus the shared contract parameters listed in `../CONTRACT.md`.

`empty_files=skip` omits protos that declare no messages or enums; the default
`emit` keeps a header-only file so Bazel can declare outputs ahead of time.

For `M<proto>=<module>`, the external module must export each mapped type under
the same TypeScript name this plugin would give it (`Outer_Inner` for nested
types): imports are namespace-qualified (`x.TypeName`), and the mapping only
replaces the module specifier, not the type names. Mappings are read from the
raw request parameter before protogen sees (and consumes) them.

### Oneof

The default form makes exclusivity a compile-time property:

```ts
export type Payment =
  | { card: Card; bank?: never; cash?: never }
  | { bank: Bank; card?: never; cash?: never }
  | { cash: Cash; card?: never; bank?: never };
```

`request.payment = { card, bank }` is a type error.

A message with several oneofs does not use a cartesian product. Each group is a
union with its own all-unset arm, and the groups are intersected, so a member of
one group may be set while another stays unset and `{}` is valid:

```ts
export type Multi =
  | { a1: string; a2?: never }
  | { a2: string; a1?: never }
  | { a1?: never; a2?: never };
// two groups: (A | unset) & (B | unset)
```

Output grows with the number of members, not their product. `oneof_style=flat`
emits plain optional members instead.

A single-member oneof is a plain optional property, with no union.

`proto3 optional` creates a synthetic oneof that is *not* a business oneof, so an
`optional string nickname = 1` stays `nickname?: string` and never becomes a
union.

## Protocol

The response declares `FEATURE_PROTO3_OPTIONAL` and
`FEATURE_SUPPORTS_EDITIONS`, with a supported edition range of proto2 through
edition 2024. Edition files are generated directly: presence features are already
resolved by `protoreflect`.

User errors — unknown or invalid parameters, malformed descriptors, missing
required annotations — are returned in `CodeGeneratorResponse.error` and the
process exits 0, which is the protocol Buf and protoc expect for input errors.
Only request/response plumbing failures (stdin unreadable, response
unwritable) exit non-zero.

The plugin resolves types only; it never parses `google.api.http` rules, so a
malformed annotation on an RPC cannot fail a types-only run.

## Tests

```sh
go test ./...
```

Golden files live in `testdata/golden` and are regenerated with:

```sh
go test ./internal/gen -update
```

`testdata/fixture.pb` is a checked-in descriptor set, so the tests do not need
`protoc` installed and cannot drift from what protoc actually sends.
