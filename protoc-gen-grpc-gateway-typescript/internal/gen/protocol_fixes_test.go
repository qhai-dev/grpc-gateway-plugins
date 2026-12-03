package gen_test

import (
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/gen"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/ir"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plugin"
)

// emptyAndFullRequest has one proto that declares nothing and one that declares
// a message, so empty_files can be observed per file.
func emptyAndFullRequest(t *testing.T) *pluginpb.CodeGeneratorRequest {
	t.Helper()

	empty := proto3File("empty/v1/empty.proto", "empty.v1")

	full := proto3File("full/v1/full.proto", "full.v1")
	full.MessageType = []*descriptorpb.DescriptorProto{
		message("Thing", scalarField("name", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)),
	}

	return &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"empty/v1/empty.proto", "full/v1/full.proto"},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{empty, full},
	}
}

// TestEmptyFilesEmitByDefault pins the default: every requested proto produces a
// file, even when it has no declarations, because Bazel declares outputs before
// running the action.
func TestEmptyFilesEmitByDefault(t *testing.T) {
	out := generateFromRequest(t, emptyAndFullRequest(t), "")

	empty, ok := out["empty/v1/empty_type.ts"]
	if !ok {
		t.Fatalf("empty proto must be emitted by default, got %v", keys(out))
	}
	if !strings.Contains(empty, "// source: empty/v1/empty.proto") {
		t.Errorf("empty file must still carry the header:\n%s", empty)
	}
	if strings.Contains(empty, "export ") {
		t.Errorf("empty file must not declare types:\n%s", empty)
	}
	if _, ok := out["full/v1/full_type.ts"]; !ok {
		t.Errorf("non-empty file is missing, got %v", keys(out))
	}
}

// TestEmptyFilesSkip covers empty_files=skip, which used to be accepted and
// silently ignored.
func TestEmptyFilesSkip(t *testing.T) {
	out := generateFromRequest(t, emptyAndFullRequest(t), "empty_files=skip")

	if _, ok := out["empty/v1/empty_type.ts"]; ok {
		t.Errorf("empty_files=skip must not emit a file for an empty proto, got %v", keys(out))
	}
	if _, ok := out["full/v1/full_type.ts"]; !ok {
		t.Errorf("empty_files=skip must keep non-empty files, got %v", keys(out))
	}
}

// editionFile is a minimal proto written with Protobuf Editions instead of
// proto2/proto3 syntax.
func editionFile() *descriptorpb.FileDescriptorProto {
	return &descriptorpb.FileDescriptorProto{
		Name:    proto.String("edition/v1/thing.proto"),
		Package: proto.String("edition.v1"),
		Syntax:  proto.String("editions"),
		Edition: descriptorpb.Edition_EDITION_2023.Enum(),
		MessageType: []*descriptorpb.DescriptorProto{
			message("Thing", scalarField("name", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)),
		},
	}
}

// TestEditionsAreSupported checks both halves of the editions contract: the
// response advertises the feature with an edition range, and an edition file is
// actually generated.
func TestEditionsAreSupported(t *testing.T) {
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"edition/v1/thing.proto"},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{editionFile()},
	}
	resp := runRequest(t, req, "", nil)
	if got := resp.GetError(); got != "" {
		t.Fatalf("edition file generation failed: %s", got)
	}

	features := resp.GetSupportedFeatures()
	if features&uint64(pluginpb.CodeGeneratorResponse_FEATURE_SUPPORTS_EDITIONS) == 0 {
		t.Error("FEATURE_SUPPORTS_EDITIONS is not declared")
	}
	if features&uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL) == 0 {
		t.Error("FEATURE_PROTO3_OPTIONAL is not declared")
	}
	if got := resp.GetMinimumEdition(); got != int32(descriptorpb.Edition_EDITION_PROTO2) {
		t.Errorf("minimum edition = %d, want EDITION_PROTO2", got)
	}
	if got := resp.GetMaximumEdition(); got != int32(descriptorpb.Edition_EDITION_2024) {
		t.Errorf("maximum edition = %d, want EDITION_2024", got)
	}

	var thing string
	for _, f := range resp.GetFile() {
		if f.GetName() == "edition/v1/thing_type.ts" {
			thing = f.GetContent()
		}
	}
	if !strings.Contains(thing, "export type Thing = {") {
		t.Errorf("edition message was not generated:\n%s", thing)
	}
}

// TestNullValueRendersAsNull pins the documented mapping of
// google.protobuf.NullValue, which must stay null rather than JsonValue.
func TestNullValueRendersAsNull(t *testing.T) {
	req := loadRequest(t, "")
	var found bool
	for _, fd := range req.GetProtoFile() {
		if fd.GetName() != "user/v1/user.proto" {
			continue
		}
		for _, m := range fd.GetMessageType() {
			if m.GetName() != "User" {
				continue
			}
			field := scalarField("explicit_null", 20, descriptorpb.FieldDescriptorProto_TYPE_ENUM)
			field.TypeName = proto.String(".google.protobuf.NullValue")
			field.JsonName = proto.String("explicitNull")
			m.Field = append(m.Field, field)
			found = true
		}
	}
	if !found {
		t.Fatal("User message not found in fixture")
	}

	userTS := generateFromRequest(t, req, "")["user/v1/user_type.ts"]
	if !strings.Contains(userTS, "explicitNull?: null;") {
		t.Errorf("NullValue must map to null:\n%s", userTS)
	}
}

// breakGetUserRule replaces GetUser's HTTP annotation with an empty rule, which
// the httprule parser rejects because it names no method or path.
func breakGetUserRule(t *testing.T, req *pluginpb.CodeGeneratorRequest) {
	t.Helper()

	for _, fd := range req.GetProtoFile() {
		if fd.GetName() != "user/v1/user.proto" {
			continue
		}
		for _, svc := range fd.GetService() {
			for _, m := range svc.GetMethod() {
				if m.GetName() != "GetUser" {
					continue
				}
				opts := &descriptorpb.MethodOptions{}
				proto.SetExtension(opts, annotations.E_Http, &annotations.HttpRule{})
				m.Options = opts
				return
			}
		}
	}
	t.Fatal("GetUser method not found in fixture")
}

// TestTypesPluginDoesNotResolveServices is the §3.3 regression guard: a broken
// google.api.http annotation on an RPC must not fail a types-only run.
func TestTypesPluginDoesNotResolveServices(t *testing.T) {
	req := loadRequest(t, "")
	breakGetUserRule(t, req)

	resp := runRequest(t, req, "", nil)
	if got := resp.GetError(); got != "" {
		t.Fatalf("types generation must ignore service annotations, got: %s", got)
	}
	if len(resp.GetFile()) == 0 {
		t.Error("expected generated files")
	}
}

// TestBrokenHTTPRuleFailsWhenServicesAreResolved proves the previous test is
// meaningful: with services enabled the same request does fail.
func TestBrokenHTTPRuleFailsWhenServicesAreResolved(t *testing.T) {
	req := loadRequest(t, "")
	breakGetUserRule(t, req)

	c := contract.DefaultOptions()
	opts := gen.DefaultOptions()
	resp := plugin.Handle(req, c, opts, func(p *protogen.Plugin) error {
		_, err := ir.NewBuilder(c, ir.BuildOptions{}).Build(p)
		return err
	})
	if !strings.Contains(resp.GetError(), "has no method/path pattern") {
		t.Fatalf("expected the http rule error with services enabled, got: %q", resp.GetError())
	}
}
