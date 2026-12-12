# Archived design documents

These documents describe the retired three-plugin design (`_type.ts` +
`_api.ts` + `_react_query.ts`) and the shared-contract review that went with it.
They are kept for reference and are no longer maintained.

- `v1.md` — the original three-generator contract specification.
- `api-v1.md` — the axios client contract.
- `v1-review.md` — review of two reference implementations against that contract.
- `buf-plugin-guide-review.md` — the Buf plugin-authoring guide checklist.
- `comparison-with-grpc-gateway-ts.md` — the first comparison with upstream.

On 2026-12-12 the axios and React Query plugins were removed. Generating a
client bakes a transport and a data layer into generated files; the replacement
direction is a types-only plugin plus an application-supplied `HttpClient`
interface. See [`../../README.md`](../../README.md) and
[`../../CONTRACT.md`](../../CONTRACT.md).

Where these documents disagree with the current code, the code and the current
contract win. In particular:

- `docs/v1.md`'s `response_body` section and its oneof text were already
  superseded; the oneof implementation is now "one union per group,
  intersected", not a cartesian product.
- `docs/v1.md` describes `long_type=bigint`; it is not implemented.
