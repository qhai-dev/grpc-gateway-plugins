package gen_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// twoFileRequest builds a package split over two files: b.proto imports
// a.proto and references its type. This is the shape that used to collapse
// silently when the IR indexed files by package instead of by path.
func twoFileRequest(t *testing.T) *pluginpb.CodeGeneratorRequest {
	t.Helper()

	a := proto3File("dual/v1/a.proto", "dual.v1")
	a.MessageType = []*descriptorpb.DescriptorProto{
		message("A", scalarField("name", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)),
	}

	b := proto3File("dual/v1/b.proto", "dual.v1")
	b.Dependency = []string{"dual/v1/a.proto"}
	b.MessageType = []*descriptorpb.DescriptorProto{
		message("B", messageField("a", 1, ".dual.v1.A")),
	}

	return &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"dual/v1/a.proto", "dual/v1/b.proto"},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{a, b},
	}
}

// TestSamePackageMultipleFiles is the regression guard for the package-keyed IR
// index: a type from another file of the same package must import that file,
// never the importing file itself.
func TestSamePackageMultipleFiles(t *testing.T) {
	out := generateFromRequest(t, twoFileRequest(t), "import_extension=.js")

	bType, ok := out["dual/v1/b_type.ts"]
	if !ok {
		t.Fatalf("missing dual/v1/b_type.ts, got %v", keys(out))
	}
	if want := `import type * as dual_v1_a_type from "./a_type.js";`; !strings.Contains(bType, want) {
		t.Errorf("b_type.ts must import the sibling file of the same package\nwant %q in:\n%s", want, bType)
	}
	if strings.Contains(bType, `from "./b_type`) {
		t.Errorf("b_type.ts must not import itself:\n%s", bType)
	}
	if !strings.Contains(bType, "a?: dual_v1_a_type.A;") {
		t.Errorf("cross-file reference must use the sibling namespace:\n%s", bType)
	}

	aType := out["dual/v1/a_type.ts"]
	if strings.Contains(aType, "import ") {
		t.Errorf("a_type.ts references nothing, so it must not import:\n%s", aType)
	}
}

// TestModuleMapParameterIsHonoured drives M<proto>=<module> through the real
// request parameter. protogen intercepts M before ParamFunc, so this fails
// unless the plugin records the mapping from the raw parameter first.
func TestModuleMapParameterIsHonoured(t *testing.T) {
	out := generateFromRequest(t, twoFileRequest(t), "import_extension=.js,Mdual/v1/a.proto=@acme/dual")

	bType := out["dual/v1/b_type.ts"]
	if want := `import type * as dual_v1_a_type from "@acme/dual";`; !strings.Contains(bType, want) {
		t.Errorf("M mapping must replace the relative import\nwant %q in:\n%s", want, bType)
	}
	if strings.Contains(bType, "a_type.js") {
		t.Errorf("a mapped proto must not keep a relative import:\n%s", bType)
	}
}

// TestModuleMapDropsGoPackageName checks protoc-gen-go's `module;import;package`
// shape: the TypeScript specifier keeps only the module part.
func TestModuleMapDropsGoPackageName(t *testing.T) {
	out := generateFromRequest(t, twoFileRequest(t), "Mdual/v1/a.proto=@acme/dual;dualpkg")

	bType := out["dual/v1/b_type.ts"]
	if want := `from "@acme/dual";`; !strings.Contains(bType, want) {
		t.Errorf("the Go package-name suffix must be dropped\nwant %q in:\n%s", want, bType)
	}
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
