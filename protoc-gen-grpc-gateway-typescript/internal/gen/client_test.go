package gen_test

import (
	"strings"
	"testing"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/gen"
)

// TestClientFactory pins the default client shape: one interface plus a factory
// taking the injected transport.
func TestClientFactory(t *testing.T) {
	out := generate(t, "import_extension=.js", nil)

	client, ok := out["user/v1/user.pb.gw.ts"]
	if !ok {
		t.Fatalf("missing user client, got %v", keys(out))
	}

	for _, want := range []string{
		// The fixed transport contract is inlined, so the client file imports
		// nothing but its types.
		"export interface RequestOptions {",
		"export type CallOptions = Omit<RequestOptions, \"url\" | \"method\" | \"body\">;",
		"export type Request = <T>(options: RequestOptions) => Promise<T>;",
		`import type * as user_v1_user_pb from "./user.pb.js";`,
		"export interface UserServiceClient {",
		"export function createUserServiceClient(send: Request): UserServiceClient {",
		"getUser(request: user_v1_user_pb.GetUserRequest, options?: CallOptions): Promise<user_v1_user_pb.User>;",

		// GET with a path variable and response_body.
		"url: `/v1/users/${encodeURIComponent(String(request.id))}`,",
		`method: "GET",`,

		// A nested path variable must be checked and encoded through optional
		// chaining, because the generated request type marks `user` optional.
		"if (request.user?.id == null) {",
		"url: `/v1/users/${encodeURIComponent(String(request.user?.id))}`.concat(",
		`method: "PATCH",`,
		"body: request.user,",

		// body: "*" sends the whole request.
		"body: request,",

		// Query parameters are explicit and never rely on a transport's
		// serializer.
		"const query = new URLSearchParams();",
		`query.append("page", String(request.page));`,
		`query.append("filter.status", String(request.filter?.status));`,
		"query.append(`labels[${key}]`, String(value));",
		"(request.ids ?? []).forEach((value) => {",

		// Methods that cannot be generated leave a comment instead of silently
		// disappearing.
		"// WatchUsers not generated: streaming RPC: not supported in v1",
		"// Ping not generated: no google.api.http annotation",
	} {
		if !strings.Contains(client, want) {
			t.Errorf("client is missing %q\n--- client ---\n%s", want, client)
		}
	}

	if _, ok := out["gateway.pb.ts"]; ok {
		t.Error("a shared runtime file must not be generated")
	}
}

// TestClientFunctions covers client_style=functions, where the transport is the
// first argument of every exported function.
func TestClientFunctions(t *testing.T) {
	out := generate(t, "", func(o *gen.Options) { o.ClientStyle = "functions" })
	client := out["user/v1/user.pb.gw.ts"]

	want := "export async function getUser(send: Request, request: user_v1_user_pb.GetUserRequest, options?: CallOptions): Promise<user_v1_user_pb.User> {"
	if !strings.Contains(client, want) {
		t.Errorf("client_style=functions is missing %q\n%s", want, client)
	}
	if strings.Contains(client, "export interface UserServiceClient") {
		t.Error("client_style=functions must not emit a service interface")
	}
}

// TestClientNone keeps the types-only mode available.
func TestClientNone(t *testing.T) {
	out := generate(t, "", func(o *gen.Options) { o.ClientStyle = "none" })

	if _, ok := out["user/v1/user.pb.gw.ts"]; ok {
		t.Error("client_style=none must not emit a client file")
	}
	if _, ok := out["user/v1/user.pb.ts"]; !ok {
		t.Error("client_style=none must still emit types")
	}
}
