package generator_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/generator"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plugin"
)

// TestNestedTypeNameCollisionFails is the regression guard for flattening two
// distinct proto types to one TypeScript name. Outer.Inner and a top-level
// Outer_Inner both become Outer_Inner; before this check the plugin emitted two
// declarations with the same name and tsc rejected the file with TS2300.
func TestNestedTypeNameCollisionFails(t *testing.T) {
	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("t/v1/c.proto"),
		Package: proto.String("t.v1"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name:       proto.String("Outer"),
				NestedType: []*descriptorpb.DescriptorProto{{Name: proto.String("Inner")}},
			},
			{Name: proto.String("Outer_Inner")},
		},
	}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"t/v1/c.proto"},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
	}

	c := contract.DefaultOptions()
	opts := generator.DefaultOptions()
	resp := plugin.Handle(req, c, opts, func(p *protogen.Plugin) error {
		return generator.GenerateAll(p, c, opts)
	})

	got := resp.GetError()
	if got == "" {
		t.Fatal("expected the flattened-name collision to fail generation")
	}
	for _, want := range []string{
		"t/v1/c.proto",
		`"Outer_Inner"`,
		"t.v1.Outer.Inner",
		"t.v1.Outer_Inner",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("error message is missing %q:\n%s", want, got)
		}
	}
}
