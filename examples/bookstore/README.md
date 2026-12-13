# Bookstore example

A complete proto API and its generated TypeScript, covering the HTTP rule
shapes the generator supports. `gen/` is real generator output, checked in so it
can be read without running protoc.

```
proto/
  common/v1/money.proto          cross-package type
  bookstore/v1/types.proto       messages, enum, oneof, optional, map, WKT
  bookstore/v1/bookstore.proto   public service, most HTTP rule shapes
  bookstore/v1/admin.proto       second service in its own file
gen/
  common/v1/money.pb.ts
  bookstore/v1/types.pb.ts
  bookstore/v1/bookstore.pb.ts
  bookstore/v1/bookstore.pb.gw.ts
  bookstore/v1/admin.pb.ts
  bookstore/v1/admin.pb.gw.ts
transport.ts                     hand-written Request implementation
usage.ts                         hand-written call sites
```

Regenerate after changing the plugin:

```sh
bash examples/bookstore/generate.sh
```

Typecheck the generated output, `transport.ts` and `usage.ts`:

```sh
cd examples/bookstore
tsc -p tsconfig.json
```

## What each scenario shows

| Proto construct | Where to look |
| --- | --- |
| Single path variable | `getShelf` → `/v1/shelves/${encodeURIComponent(String(request.shelf))}` |
| Nested path variable | `updateBook` → checks `request.book?.name`, encodes it |
| Multi-segment variable | `updateBook`, `moveBook` → `encodePathSegments(...)`, so `shelves/1/books/42` keeps its slashes |
| Fixed sub-template | `getLegacyShelf` → URL is always `/v1/legacy/shelf`; the request is unused, so the body has `void request;` |
| Custom verb | `moveBook` → `/v1/${...}:move` |
| Query: scalar, enum, bool, int64 | `listBooks` → `pageSize`, `filter.genre`, `includeOutOfStock`, `minUnits` |
| Query: nested message | `listBooks` → `filter.author.name`, `filter.author.bio` |
| Query: repeated | `listBooks` → `orderBy` repeated once per value |
| Query: map | `listBooks` → `labels[floor]`, `filter.attributes[lang]` |
| Query: Timestamp | `listBooks` → `filter.publishedAfter`, `updatedAfter` as RFC3339 strings |
| `body: "*"` | `admin.createShelf` → `body: request` |
| `body: "field"` | `createBook` → `body: request.book`; `moveBook` → `body: request.destination` |
| `response_body` | `getBook` / `getBookBinding2` return `Book`, not `GetBookResponse` |
| `additional_bindings` | `getBookBinding2` → `/v1/isbn/{isbn}`, with its own query fields |
| Cross-file, same package | `bookstore.pb.gw.ts` imports `./types.pb.js` |
| Cross-package | `types.pb.ts` imports `../../common/v1/money.pb.js` |
| `google.protobuf.Struct` | `getShelfStats` returns `Record<string, JsonValue>`; the client file declares `JsonValue` |
| `google.protobuf.Empty` | `admin.deleteShelf` returns `Record<string, never>` |
| `google.protobuf.Timestamp` | `Book.publishedAt`, `Shelf.createdAt` are `string` |
| `google.protobuf.Duration` | `Book.loanPeriod` is a string such as `"336h"` |
| `google.protobuf.Any` | `Book.extra` is `{ "@type": string; [key: string]: unknown }` |
| oneof | `Book.availability` is a union with an all-unset arm |
| `optional` | `Book.rating`, `Shelf.description` stay plain optional properties |
| map field | `Shelf.labels`, `Book.attributes` |
| enum | `Genre` is a string union |
| Server streaming | `WatchBooks` skipped with a comment |
| Client streaming | `ImportBooks` skipped with a comment |
| No HTTP annotation | `Ping` skipped with a comment |

## The generated surface

Every proto file gets its own pair of modules, named like the Go toolchain:

```ts
// bookstore/v1/bookstore.pb.gw.ts
export interface RequestOptions {
  url: string;
  method: string;
  body?: unknown;
  headers?: HeadersInit;
  signal?: AbortSignal;
}
export type CallOptions = Omit<RequestOptions, "url" | "method" | "body">;
export type Request = <T>(options: RequestOptions) => Promise<T>;

export interface BookstoreServiceClient {
  getShelf(request: bookstore_v1_bookstore_pb.GetShelfRequest, options?: CallOptions): Promise<bookstore_v1_types_pb.Shelf>;
  listBooks(request: bookstore_v1_bookstore_pb.ListBooksRequest, options?: CallOptions): Promise<bookstore_v1_bookstore_pb.ListBooksResponse>;
  getBook(request: bookstore_v1_bookstore_pb.GetBookRequest, options?: CallOptions): Promise<bookstore_v1_types_pb.Book>;
  getBookBinding2(request: bookstore_v1_bookstore_pb.GetBookRequest, options?: CallOptions): Promise<bookstore_v1_types_pb.Book>;
  // ...
}

export function createBookstoreServiceClient(send: Request): BookstoreServiceClient {
  return {
    async getShelf(request, options) {
      if (request.shelf == null) {
        throw new Error("missing required path parameter: shelf");
      }
      return send<bookstore_v1_types_pb.Shelf>({
        ...options,
        url: `/v1/shelves/${encodeURIComponent(String(request.shelf))}`,
        method: "GET",
      });
    },
    // ...
  };
}
```

`Request` is just a function type. `transport.ts` implements it with `fetch`:

```ts
const send = createFetchClient({ baseUrl: "https://api.example.com" });
const bookstore = createBookstoreServiceClient(send);

const book = await bookstore.getBook({ shelf: "shelves/1", bookId: "42" });
```

The same `Request` can be wrapped with auth, retries, logging or a test double
without regenerating anything; `usage.ts` wraps it with a bearer token. The
generated client file declares the three fixed types itself, so there is no
shared runtime module and no import to keep in sync.

## Notes

- Query keys use the emitted field names (JSON names by default, proto names
  with `use_proto_names=true`). Nested fields use dots, repeated fields repeat
  the key, and maps use the bracket form the gateway parses.
- Only `null`/`undefined` are omitted from the query string, so `0`, `false`
  and `""` still reach the server.
- `int64` is a string by default (`long_type=string`), matching protojson.
- Streaming is skipped in v1. The client file lists every skipped RPC with the
  reason, so an omission is visible rather than silent.
