# Same proto, two generators

One proto (`proto/compare/v1/widget.proto`), two TypeScript generators, both
outputs checked in so the difference is reviewable as a plain diff:

```sh
diff -u protoc-gen-grpc-gateway-ts/compare/v1/widget.pb.ts \
        protoc-gen-grpc-gateway-typescript/compare/v1/widget_type.ts
```

| Directory | Generator |
| --- | --- |
| `protoc-gen-grpc-gateway-typescript/` | this repository's plugin (`_type.ts`, types only) |
| `protoc-gen-grpc-gateway-ts/` | [grpc-ecosystem/protoc-gen-grpc-gateway-ts](https://github.com/grpc-ecosystem/protoc-gen-grpc-gateway-ts) at `36143bb` (2022-06-22) |

The proto deliberately covers the shapes where the two tools disagree: a
well-known type (Timestamp), `bytes`, a map with a non-string key, `json_name`, a
nested message and enum, a single oneof, two oneofs in one message, an annotated
RPC, a body RPC, and an RPC with no `google.api.http` rule.

## Regenerating

```sh
./generate.sh
```

The script builds this repository's plugin, clones and builds upstream at the
pinned commit, and runs both through the same `protoc`. It needs `protoc`, Go, and
network access for the clone.

## Notes

- Upstream also emits `fetch.pb.ts`, its shared fetch/streaming runtime. It is
  boilerplate rather than proto-derived, so it is ignored by git and not checked
  in; the generated `widget.pb.ts` imports it.
- Upstream imports `../../google/protobuf/timestamp.pb` instead of inlining the
  Timestamp mapping, so its output expects the WKT TypeScript modules to be
  generated separately.
- The upstream output is generated on Linux. It derives import paths with
  `filepath`, so running the same plugin on Windows produces `..\..\fetch.pb`
  and other backslash paths.
