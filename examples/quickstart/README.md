# Quickstart example

A small `UserService` proto and the TypeScript client generated from it. The
generated file is checked in next to the proto so you can read it directly:

```
proto/quickstart/v1/user.proto
proto/quickstart/v1/user.pb.gw.ts   generated
usage.ts                            hand-written call sites and injected HttpRequest
generate.sh                         regenerate the generated file
```

Regenerate:

```sh
bash examples/quickstart/generate.sh
```

Typecheck (uses the bookstore example's installed TypeScript):

```sh
cd examples/quickstart
npm install
npm run typecheck
```

What the generated file contains:

- `User`, `UserRole`, request/response messages and the fixed `HttpRequest` /
  `HttpRequestOptions` / `HttpCallOptions` contract.
- `createUserService(send: HttpRequest)`: the transport is injected by the
  application, never generated.
- Explicit URL construction: path variables are `encodeURIComponent`-encoded,
  query parameters are appended to `URLSearchParams` (repeated keys and
  `labels[key]` map form included), and `body: "user"` sends only that field.
- `UpdateUser` resolves `{user.id}` to `request.user?.id` and sends
  `body: request.user`.
