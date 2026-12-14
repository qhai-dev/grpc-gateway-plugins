// Hand-written example: this file is not generated. It shows what calling the
// generated clients looks like, and how to swap the transport.
import { createFetchClient, HttpError } from "./transport.js";
import type { HttpRequest, HttpRequestOptions } from "./transport.js";
import { createBookstoreServiceClient } from "./gen/bookstore/v1/bookstore.pb.gw.js";
import { createShelfAdminServiceClient } from "./gen/bookstore/v1/admin.pb.gw.js";

/**
 * A transport wrapper: the generated clients only know HttpRequest, so auth,
 * logging, retries or a mock can be layered on without touching generated code.
 */
function withBearer(inner: HttpRequest, token: string): HttpRequest {
  return <T>(request: HttpRequestOptions): Promise<T> => {
    const headers = new Headers(request.headers);
    headers.set("Authorization", `Bearer ${token}`);
    return inner<T>({ ...request, headers });
  };
}

export async function runExample(): Promise<void> {
  // The reference fetch transport. baseUrl is only a prefix; every generated
  // URL is an absolute path such as /v1/shelves/1/books.
  const http = withBearer(
    createFetchClient({
      baseUrl: "https://api.example.com",
      headers: { "X-Client": "bookstore-example" },
    }),
    "secret-token",
  );

  const bookstore = createBookstoreServiceClient(http);
  const admin = createShelfAdminServiceClient(http);

  // GET /v1/shelves/{shelf}
  const shelf = await bookstore.getShelf({ shelf: "shelves/1" });
  console.log(shelf.theme, shelf.capacity);

  // GET /v1/{shelf=legacy}/shelf: the path segment is fixed, so the argument
  // object is not read and the generated body contains `void request;`.
  const legacy = await bookstore.getLegacyShelf({});
  console.log(legacy.name);

  // GET /v1/shelves/{shelf}/books with every query shape:
  // scalar, enum, nested message, timestamp, repeated, map, bool, int64.
  const page = await bookstore.listBooks({
    shelf: "shelves/1",
    pageSize: 20,
    pageToken: "",
    filter: {
      genre: "GENRE_TECHNICAL",
      author: { name: "Ada" },
      publishedAfter: "2024-01-01T00:00:00Z",
      minPrice: 9.99,
      tags: ["typescript", "api"],
      attributes: { lang: "en" },
      inStockOnly: false,
    },
    orderBy: ["title", "publishedAt"],
    labels: { floor: "2" },
    includeOutOfStock: false,
    minUnits: "3", // int64 is a string by default
    updatedAfter: "2024-06-01T00:00:00Z",
  });
  console.log(page.books?.length, page.nextPageToken);

  // GET /v1/shelves/{shelf}/books/{book_id}, response_body: "book"
  const book = await bookstore.getBook({ shelf: "shelves/1", bookId: "42" });
  console.log(book.title);

  // The additional binding: GET /v1/isbn/{isbn}, also response_body: "book".
  // Its query parameters are derived from its own bound path, so shelf and
  // bookId are optional here and isbn is required.
  const byIsbn = await bookstore.getBookBinding2({ isbn: "978-0-00-000000-0" });
  console.log(byIsbn.title);

  // POST /v1/shelves/{shelf}/books, body: "book"
  const created = await bookstore.createBook({
    shelf: "shelves/1",
    book: { title: "New Book", genre: "GENRE_FICTION" },
  });
  console.log(created.name);

  // PATCH /v1/{book.name=shelves/*/books/*}, body: "book"
  // book.name is multi-segment: its slashes stay literal in the URL.
  const updated = await bookstore.updateBook({
    book: { name: "shelves/1/books/42", title: "Updated Title" },
    updateMask: "title,price",
  });
  console.log(updated.title);

  // POST /v1/{name=shelves/*/books/*}:move, body: "destination"
  const moved = await bookstore.moveBook({
    name: "shelves/1/books/42",
    destination: { name: "shelves/2/books/42" },
  });
  console.log(moved.name);

  // GET /v1/books:search — a verb after a literal path, with query parameters.
  const found = await bookstore.searchBooks({
    query: "typescript",
    filter: { genre: "GENRE_TECHNICAL" },
    pageSize: 10,
  });
  console.log(found.books?.length);

  // google.protobuf.Struct becomes Record<string, JsonValue>.
  const stats = await bookstore.getShelfStats({ shelf: "shelves/1" });
  console.log(stats["bookCount"]);

  // POST /v1/shelves, body: "*" — the whole Shelf is the body.
  const newShelf = await admin.createShelf({
    name: "shelves/3",
    theme: "history",
    labels: { floor: "1" },
  });
  console.log(newShelf.name);

  // DELETE /v1/shelves/{shelf}, returning google.protobuf.Empty.
  const empty = await admin.deleteShelf({ shelf: "shelves/3" });
  console.log(empty);

  // Per-call options flow through the transport; the generated client never
  // overrides headers or signal.
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 5_000);
  try {
    await bookstore.listBooks({ shelf: "shelves/1", pageSize: 5 }, { signal: controller.signal });
  } finally {
    clearTimeout(timer);
  }

  // A non-2xx response rejects with HttpError from the reference transport.
  try {
    await bookstore.getShelf({ shelf: "shelves/does-not-exist" });
  } catch (err) {
    if (err instanceof HttpError) {
      console.error(err.status, err.detail);
    } else {
      throw err;
    }
  }

  // Not generated in v1, by design:
  //   bookstore.watchBooks(...)  // server streaming
  //   admin.importBooks(...)     // client streaming
  // The generated files carry a comment for each skipped RPC.
}
