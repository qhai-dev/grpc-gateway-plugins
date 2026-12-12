# The types contract, in one place

`protoc-gen-grpc-gateway-typescript` turns protobuf descriptors into TypeScript
type declarations that describe the **JSON form** grpc-gateway sends and
accepts. This file defines that contract: file naming, field names, type names,
the type mapping, imports and parameters. The golden tests in
`protoc-gen-grpc-gateway-typescript/internal/gen` assert it.

Nothing here describes a transport. The plugin never reads `google.api.http`
annotations and never inspects services; a future client generator will consume
the same types through an application-supplied `HttpClient` interface.

## Files

| Rule | Value |
| --- | --- |
| Output | `<base>_type.ts` |
| `<base>` | proto path with `.proto` removed, e.g. `user/v1/user` |
| Which protos | exactly those in `file_to_generate`; imports are never generated |
| Empty files | emitted with a header by default, so Bazel can declare outputs ahead of time; `empty_files=skip` omits them |
| Well-known types | `google/protobuf/*.proto` is never generated, even under Buf's `include_imports` |

The generated header carries `// @grpc-gateway-typescript-contract: v1`, the
source proto path, and `DO NOT EDIT`.

## Field names

`json_name` (lowerCamelCase) by default, because that is what protojson puts on
the wire. `use_proto_names=true` switches to the proto field name, for gateways
whose marshaler uses `OrigName`.

All singular fields are optional (`?:`). In the JSON form this contract speaks,
an unset scalar and a zero scalar are both absent, so the type cannot promise
presence. `proto3 optional` is not special: it is still `?:`.

## Type names

Nesting folds into the name with `nested_name_separator` (`Outer.Inner` →
`Outer_Inner`). The mapping must stay **injective within one generated file**: if
two proto types would share a TypeScript name — a nested `Outer.Inner` and a
top-level `Outer_Inner`, say — generation fails and asks for a rename instead of
emitting duplicate declarations that TypeScript rejects with TS2300.

## Type mapping

| Proto | TypeScript |
| --- | --- |
| `int32`, `uint32`, `sint32`, `fixed32`, `sfixed32`, `float`, `double` | `number` |
| `int64`, `uint64`, `sint64`, `fixed64`, `sfixed64` | `string` (protojson; `long_type=number` opts out) |
| `bool` | `boolean` |
| `string`, `bytes` | `string` (`bytes` is base64, as in protojson) |
| `enum` | string literal union (or `const`/`enum` with `enum_style`) |
| `map<K,V>` | `Record<string, V>` — JSON keys are always strings |
| `repeated T` | `T[]` |
| `google.protobuf.Timestamp` | `string` (RFC3339) |
| `google.protobuf.Duration` | `string` (e.g. `"3.5s"`) |
| `google.protobuf.FieldMask` | `string` (comma-separated paths) |
| `google.protobuf.Struct` | `Record<string, JsonValue>` |
| `google.protobuf.Value` | `JsonValue` |
| `google.protobuf.ListValue` | `JsonValue[]` |
| `google.protobuf.Empty` | `Record<string, never>` |
| `google.protobuf.Any` | `{ "@type": string; [key: string]: unknown }` |
| `google.protobuf.*Value` | `T \| null` |
| `google.protobuf.NullValue` | `null` |

`long_type=bigint` is not offered: `JSON.stringify` throws on a `BigInt`.

### Oneof

`oneof_style=union` (default) emits one union per oneof and **intersects the
groups**. Each group carries its own all-unset arm, so a member of one group may
be set while another stays unset, and `{}` is valid; members of the same group
stay mutually exclusive.

```ts
export type Payment =
  | { card: Card; bank?: never; cash?: never }
  | { bank: Bank; card?: never; cash?: never }
  | { cash: Cash; card?: never; bank?: never };

// two groups: (A | A-unset) & (B | B-unset), never a cartesian product
export type Multi = (
  | { a1: string; a2?: never }
  | { a2: string; a1?: never }
  | { a1?: never; a2?: never }
) & (
  | { b1: number; b2?: never }
  | { b2: number; b1?: never }
  | { b1?: never; b2?: never }
);
```

`request.payment = { card, bank }` is a type error. Output grows with the number
of members, not their product. A single-member oneof is a plain optional
property. `oneof_style=flat` emits plain optional members instead.

A synthetic oneof from `proto3 optional` is not a business oneof and never
becomes a union.

## Imports

- Same file: the bare type name.
- Another generated proto: `import type * as <alias> from "<relative>"`, where the
  alias folds the whole proto path into one identifier
  (`user/v1/address.proto` → `user_v1_address_type`). A namespace import cannot
  collide when two files export the same type name.
- External modules: `M<proto>=<module>`, same syntax as protoc-gen-go. Mapped
  specifiers never get the relative import extension. The external module must
  export every mapped type under the same name this contract would give it
  (`Outer_Inner` for nested types); only the module specifier is replaced.
- `import_extension=.js` replaces the `.ts` extension on relative imports only:
  `./user_type.ts` becomes `./user_type.js`, and `user.types.ts` becomes
  `user.types.js`. Package specifiers are untouched.

Every import is `import type`: nothing generated here exists at runtime.

## Parameters

| Parameter | Default | Meaning |
| --- | --- | --- |
| `types_suffix` | `_type.ts` | output suffix |
| `import_extension` | (empty) | extension appended to relative imports |
| `use_proto_names` | `false` | use proto field names |
| `empty_files` | `emit` | `emit` or `skip` |
| `long_type` | `string` | `string` or `number` |
| `nested_name_separator` | `_` | `Outer_Inner` separator |
| `M<proto>=<module>` | none | external type module mapping, repeatable |
| `enum_style` | `union` | `union`, `const` or `enum` |
| `oneof_style` | `union` | `union` or `flat` |
| `emit_comments` | `true` | render proto leading comments as JSDoc |

Unknown parameters, malformed values and duplicate non-repeatable parameters are
reported as generation errors. Repeated `M` entries are allowed; the last wins,
matching protoc-gen-go.

## Protocol

The response declares `FEATURE_PROTO3_OPTIONAL` and
`FEATURE_SUPPORTS_EDITIONS`, with a supported range of proto2 through edition
2024. Edition files are read through `protoreflect`, which already resolves
presence features.

User errors — bad parameters, malformed descriptors, duplicate type names — go
into `CodeGeneratorResponse.error` and the process exits 0, which is what Buf
and protoc expect. Only request/response plumbing failures exit non-zero.
