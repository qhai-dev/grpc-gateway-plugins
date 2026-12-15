package generator_test

import (
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/generator"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/naming"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plugin"
)

// runRequest feeds a request through the real entry point: parameter parsing
// (including M mappings), descriptor preparation, model construction, rendering and
// response assembly. No step of the production path is simulated.
func runRequest(t *testing.T, req *pluginpb.CodeGeneratorRequest, parameter string, mutate func(*generator.Options)) *pluginpb.CodeGeneratorResponse {
	t.Helper()

	req.Parameter = proto.String(parameter)
	c := naming.DefaultOptions()
	opts := generator.DefaultOptions()
	if mutate != nil {
		mutate(opts)
	}
	return plugin.Handle(req, c, opts, func(p *protogen.Plugin) error {
		return generator.GenerateAll(p, c, opts)
	})
}
