package generator_test

import (
	"strings"
	"testing"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/generator"
)

// TestClientFactory pins the default client shape: one interface plus a factory
// taking the injected transport.
func TestClientFactory(t *testing.T) {
	out := generate(t, "import_extension=.js", nil)

	client, ok := out["user/v1/user.pb.gw.ts"]
	if !ok {
		t.Fatalf("missing user file, got %v", keys(out))
	}

	for _, want := range []string{
		// The fixed transport contract is inlined in the same file as the types.
		"export interface HttpRequestOptions {",
		"export type HttpCallOptions = Omit<HttpRequestOptions, \"url\" | \"method\" | \"body\">;",
		"export type HttpRequest = <T>(options: HttpRequestOptions) => Promise<T>;",
		// A type from this proto is referenced by its local name; only a type
		// from another proto is imported.
		"export interface UserServiceClient {",
		"export function createUserServiceClient(send: HttpRequest): UserServiceClient {",
		"getUser(request: GetUserRequest, options?: HttpCallOptions): Promise<User>;",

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

	if _, ok := out["gateway.pb.gw.ts"]; ok {
		t.Error("a shared runtime file must not be generated")
	}
	if strings.Contains(client, `from "./user.pb.js"`) {
		t.Errorf("a file must not import itself:\n%s", client)
	}
	if _, ok := out["user/v1/user.pb.ts"]; ok {
		t.Error("the client must share the single output file, not get a separate types file")
	}
}

// TestClientFunctions covers client_style=functions, where the transport is the
// first argument of every exported function.
func TestClientFunctions(t *testing.T) {
	out := generate(t, "", func(o *generator.Options) { o.ClientStyle = "functions" })
	client := out["user/v1/user.pb.gw.ts"]

	want := "export async function getUser(send: HttpRequest, request: GetUserRequest, options?: HttpCallOptions): Promise<User> {"
	if !strings.Contains(client, want) {
		t.Errorf("client_style=functions is missing %q\n%s", want, client)
	}
	if strings.Contains(client, "export interface UserServiceClient") {
		t.Error("client_style=functions must not emit a service interface")
	}
}

// TestClientNone keeps the types-only mode available.
func TestClientNone(t *testing.T) {
	out := generate(t, "", func(o *generator.Options) { o.ClientStyle = "none" })

	user, ok := out["user/v1/user.pb.gw.ts"]
	if !ok {
		t.Fatal("client_style=none must still emit types")
	}
	if strings.Contains(user, "UserServiceClient") || strings.Contains(user, "HttpRequest") {
		t.Errorf("client_style=none must not emit client declarations:\n%s", user)
	}
}
