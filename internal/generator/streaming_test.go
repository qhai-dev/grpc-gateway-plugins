package generator_test

import (
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func postRule(path string) *annotations.HttpRule {
	return &annotations.HttpRule{Pattern: &annotations.HttpRule_Post{Post: path}}
}

// TestServerStreamingIsGenerated checks that a server-streaming method returns
// the stream handle synchronously and uses the serverStream transport call.
func TestServerStreamingIsGenerated(t *testing.T) {
	method := methodWithRule("WatchThings", "api.v1.Req", "api.v1.Res", getRule("/v1/things/{id}"))
	method.ServerStreaming = proto.Bool(true)

	out := generateFromRequest(t, serviceRequest(method), "")
	client := out["api/v1/thing.pb.gw.ts"]

	for _, want := range []string{
		"export interface ServerStream<T> {",
		"onEvent(listener: (data: T) => void): () => void;",
		"onError(handler: (error: Error) => void): void;",
		"close(): void;",
		"export interface DuplexStream<TIn, TOut> extends ServerStream<TOut> {",
		"serverStream<T>(options: HttpRequestOptions): ServerStream<T>;",
		"duplexStream<TIn, TOut>(options: HttpRequestOptions): DuplexStream<TIn, TOut>;",
		"WatchThings(request: Req, options?: HttpCallOptions): ServerStream<Res>;",
		"WatchThings(request: Req, options?: HttpCallOptions): ServerStream<Res> {",
		"return send.serverStream<Res>({",
		"url: `/v1/things/${encodeURIComponent(String(request.id))}`",
	} {
		if !strings.Contains(client, want) {
			t.Errorf("client is missing %q\n%s", want, client)
		}
	}
	if strings.Contains(client, "async WatchThings") {
		t.Errorf("streaming method must not be async\n%s", client)
	}
}

// TestBidiStreamingWithBodySendsRequest checks that a bidi method with body "*"
// takes the request and passes it as the initial body.
func TestBidiStreamingWithBodySendsRequest(t *testing.T) {
	rule := postRule("/v1/chat")
	rule.Body = "*"
	method := methodWithRule("Chat", "api.v1.Req", "api.v1.Res", rule)
	method.ClientStreaming = proto.Bool(true)
	method.ServerStreaming = proto.Bool(true)

	out := generateFromRequest(t, serviceRequest(method), "")
	client := out["api/v1/thing.pb.gw.ts"]

	for _, want := range []string{
		"Chat(request: Req, options?: HttpCallOptions): DuplexStream<Req, Res>;",
		"return send.duplexStream<Req, Res>({",
		"body: request,",
	} {
		if !strings.Contains(client, want) {
			t.Errorf("client is missing %q\n%s", want, client)
		}
	}
}

// TestBidiStreamingWithoutRequestOmitsRequestParam checks that a bidi method
// with no path variable, query field or body needs no request argument because
// all messages travel on the stream.
func TestBidiStreamingWithoutRequestOmitsRequestParam(t *testing.T) {
	file := proto3File("api/v1/chat.proto", "api.v1")
	file.MessageType = []*descriptorpb.DescriptorProto{
		message("Req"),
		message("Res", scalarField("text", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)),
	}
	method := methodWithRule("Chat", "api.v1.Req", "api.v1.Res", postRule("/v1/chat"))
	method.ClientStreaming = proto.Bool(true)
	method.ServerStreaming = proto.Bool(true)
	file.Service = []*descriptorpb.ServiceDescriptorProto{{
		Name:   proto.String("ChatService"),
		Method: []*descriptorpb.MethodDescriptorProto{method},
	}}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"api/v1/chat.proto"},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
	}

	out := generateFromRequest(t, req, "")
	client := out["api/v1/chat.pb.gw.ts"]

	for _, want := range []string{
		"Chat(options?: HttpCallOptions): DuplexStream<Req, Res>;",
		"Chat(options?: HttpCallOptions): DuplexStream<Req, Res> {",
		"return send.duplexStream<Req, Res>({",
	} {
		if !strings.Contains(client, want) {
			t.Errorf("client is missing %q\n%s", want, client)
		}
	}
	if strings.Contains(client, "void request;") {
		t.Errorf("request-less bidi method must not reference request\n%s", client)
	}
}

// TestClientOnlyStreamingIsSkippedAndPruned checks that client-streaming-only
// RPCs have no HTTP route, so they are skipped and their messages are pruned.
func TestClientOnlyStreamingIsSkippedAndPruned(t *testing.T) {
	file := proto3File("api/v1/upload.proto", "api.v1")
	file.MessageType = []*descriptorpb.DescriptorProto{
		message("Req", scalarField("id", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)),
		message("Res", scalarField("id", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)),
		message("UploadReq", scalarField("data", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)),
		message("UploadRes", scalarField("id", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)),
	}
	upload := methodWithRule("Upload", "api.v1.UploadReq", "api.v1.UploadRes", postRule("/v1/upload"))
	upload.ClientStreaming = proto.Bool(true)
	file.Service = []*descriptorpb.ServiceDescriptorProto{{
		Name: proto.String("UploadService"),
		Method: []*descriptorpb.MethodDescriptorProto{
			methodWithRule("GetThing", "api.v1.Req", "api.v1.Res", getRule("/v1/things/{id}")),
			upload,
		},
	}}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"api/v1/upload.proto"},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
	}

	out := generateFromRequest(t, req, "")
	client := out["api/v1/upload.pb.gw.ts"]

	for _, want := range []string{
		"// Upload not generated: client-streaming RPC: not supported",
		"export type HttpRequest = <T>",
	} {
		if !strings.Contains(client, want) {
			t.Errorf("client is missing %q\n%s", want, client)
		}
	}
	for _, unwanted := range []string{
		"Upload(",
		"export type UploadReq =",
		"export type UploadRes =",
		"export interface ServerStream<T>",
	} {
		if strings.Contains(client, unwanted) {
			t.Errorf("client must not contain %q\n%s", unwanted, client)
		}
	}
}

// TestStreamingSkipSkipsServerStream covers streaming=skip on a server stream.
func TestStreamingSkipSkipsServerStream(t *testing.T) {
	method := methodWithRule("WatchThings", "api.v1.Req", "api.v1.Res", getRule("/v1/things/{id}"))
	method.ServerStreaming = proto.Bool(true)

	out := generateFromRequest(t, serviceRequest(method), "streaming=skip")
	client := out["api/v1/thing.pb.gw.ts"]

	if !strings.Contains(client, "// WatchThings not generated: streaming RPC skipped (streaming=skip)") {
		t.Errorf("client is missing the skip comment\n%s", client)
	}
	for _, unwanted := range []string{"ServerStream", "DuplexStream", "serverStream", "duplexStream"} {
		if strings.Contains(client, unwanted) {
			t.Errorf("skipped streaming must not emit %q\n%s", unwanted, client)
		}
	}
}

// TestFunctionsStyleStreaming checks that functions style puts the transport
// first and still returns a stream handle synchronously.
func TestFunctionsStyleStreaming(t *testing.T) {
	method := methodWithRule("WatchThings", "api.v1.Req", "api.v1.Res", getRule("/v1/things/{id}"))
	method.ServerStreaming = proto.Bool(true)

	out := generateFromRequest(t, serviceRequest(method), "client_style=functions")
	client := out["api/v1/thing.pb.gw.ts"]

	for _, want := range []string{
		"export interface StreamingHttpRequest extends HttpRequest {",
		"export function WatchThings(send: StreamingHttpRequest, request: Req, options?: HttpCallOptions): ServerStream<Res> {",
		"return send.serverStream<Res>({",
	} {
		if !strings.Contains(client, want) {
			t.Errorf("client is missing %q\n%s", want, client)
		}
	}
	if strings.Contains(client, "export async function WatchThings") {
		t.Errorf("streaming function must not be async\n%s", client)
	}
}

// TestFactoryStreamingUsesStreamingTransport checks that a factory whose
// service has a streaming method requires the streaming transport contract.
func TestFactoryStreamingUsesStreamingTransport(t *testing.T) {
	method := methodWithRule("WatchThings", "api.v1.Req", "api.v1.Res", getRule("/v1/things/{id}"))
	method.ServerStreaming = proto.Bool(true)

	out := generateFromRequest(t, serviceRequest(method), "")
	client := out["api/v1/thing.pb.gw.ts"]
	for _, want := range []string{
		"export type HttpRequest = <T>(options: HttpRequestOptions) => Promise<T>;",
		"export interface StreamingHttpRequest extends HttpRequest {",
		"export function createThingService(send: StreamingHttpRequest): ThingService {",
	} {
		if !strings.Contains(client, want) {
			t.Errorf("client is missing %q\n%s", want, client)
		}
	}
}

// TestFunctionsStyleTransportPerMethod checks that unary functions keep the
// narrow HttpRequest parameter while streaming functions require the wider
// StreamingHttpRequest.
func TestFunctionsStyleTransportPerMethod(t *testing.T) {
	unary := methodWithRule("GetThing", "api.v1.Req", "api.v1.Res", getRule("/v1/things/{id}"))
	streaming := methodWithRule("WatchThings", "api.v1.Req", "api.v1.Res", getRule("/v1/watch/{id}"))
	streaming.ServerStreaming = proto.Bool(true)

	out := generateFromRequest(t, serviceRequest(unary, streaming), "client_style=functions")
	client := out["api/v1/thing.pb.gw.ts"]
	for _, want := range []string{
		"export async function GetThing(send: HttpRequest, request: Req, options?: HttpCallOptions): Promise<Res> {",
		"export function WatchThings(send: StreamingHttpRequest, request: Req, options?: HttpCallOptions): ServerStream<Res> {",
	} {
		if !strings.Contains(client, want) {
			t.Errorf("client is missing %q\n%s", want, client)
		}
	}
}
