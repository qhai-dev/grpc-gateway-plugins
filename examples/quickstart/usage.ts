// Hand-written example: this file is not generated. The application supplies
// HttpRequest; the generated client only builds the URL, query, headers/body
// shape and calls that function.
import type { HttpRequest, HttpRequestOptions } from "./proto/quickstart/v1/user.pb.gw.js";
import { createUserService } from "./proto/quickstart/v1/user.pb.gw.js";

// A tiny transport you own. Swap it for axios, a mock, or a wrapper that adds
// auth/retries without touching generated code.
const send: HttpRequest = async <T>(options: HttpRequestOptions): Promise<T> => {
  const init: RequestInit = {
    method: options.method,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers as Record<string, string> | undefined),
    },
  };
  if (options.body !== undefined) init.body = JSON.stringify(options.body);
  if (options.signal !== undefined) init.signal = options.signal;
  const response = await fetch(new URL(options.url, "https://api.example.com"), init);
  if (!response.ok) {
    throw new Error(`HTTP ${response.status}: ${await response.text()}`);
  }
  return (await response.json()) as T;
};

const users = createUserService(send);

async function main(): Promise<void> {
  // POST /v1/users, body: { user: ... }
  const created = await users.CreateUser({
    user: {
      displayName: "Ada Lovelace",
      email: "ada@example.com",
      role: "USER_ROLE_ADMIN",
      active: true,
      labels: { team: "platform" },
    },
  });
  console.log(created.id);

  // GET /v1/users/{id}
  const fetched = await users.GetUser({ id: created.id ?? "" });
  console.log(fetched.displayName, fetched.createdAt);

  // GET /v1/users?pageSize=20&query=ada&roles=USER_ROLE_ADMIN&activeOnly=true&labels[team]=platform
  const page = await users.ListUsers({
    pageSize: 20,
    query: "ada",
    roles: ["USER_ROLE_ADMIN"],
    activeOnly: true,
    labels: { team: "platform" },
  });
  console.log(page.users?.length, page.nextPageToken);

  // PATCH /v1/users/{user.id}, body: user, query: updateMask=displayName
  const updated = await users.UpdateUser({
    user: { id: created.id ?? "", displayName: "Ada" },
    updateMask: "displayName",
  });
  console.log(updated.displayName);
}

void main();
