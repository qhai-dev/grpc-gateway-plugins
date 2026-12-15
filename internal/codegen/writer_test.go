package codegen

import (
	"strings"
	"testing"
)

// TestAddNamespaceImportCollapsesRepeatedModule pins the dedupe behaviour that
// keeps output stable when many fields reference one external file.
func TestAddNamespaceImportCollapsesRepeatedModule(t *testing.T) {
	f := NewFile("// header\n")
	first := f.AddNamespaceImport("./address_type", "common_v1_address_type")
	second := f.AddNamespaceImport("./address_type", "common_v1_address_type")

	if first != "common_v1_address_type" || second != first {
		t.Fatalf("aliases differ: %q / %q", first, second)
	}
	if got := strings.Count(f.WriteString(), "import type * as"); got != 1 {
		t.Errorf("expected exactly one import, got %d:\n%s", got, f.WriteString())
	}
}

// TestBodyAndImports exposes the scratch-file accessors used to assemble the
// client file from a body rendered before its imports are known.
func TestBodyAndImports(t *testing.T) {
	f := NewFile("// header\n")
	f.AddNamespaceImport("./z", "z_ns")
	f.AddNamespaceImport("./a", "a_ns")
	f.P("export const x = 1;")

	if got := f.Body(); got != "export const x = 1;\n" {
		t.Errorf("Body() = %q", got)
	}
	imports := f.Imports()
	if len(imports) != 2 || imports[0].Module != "./a" || imports[1].Module != "./z" {
		t.Errorf("Imports() is not sorted: %+v", imports)
	}
}

// TestAddNamespaceImportResolvesAliasCollisions covers the folding hazard: a.b/c.proto and a/b.c.proto both
// fold to a_b_c_type, and duplicate bindings would not compile.
func TestAddNamespaceImportResolvesAliasCollisions(t *testing.T) {
	f := NewFile("// header\n")
	first := f.AddNamespaceImport("./a.b/c_type", "a_b_c_type")
	second := f.AddNamespaceImport("./a/b.c_type", "a_b_c_type")

	if first != "a_b_c_type" {
		t.Errorf("first alias = %q, want a_b_c_type", first)
	}
	if second == first {
		t.Errorf("colliding modules got the same alias %q", second)
	}
	if second != "a_b_c_type_2" {
		t.Errorf("second alias = %q, want a_b_c_type_2", second)
	}

	out := f.WriteString()
	for _, want := range []string{
		`import type * as a_b_c_type from "./a.b/c_type";`,
		`import type * as a_b_c_type_2 from "./a/b.c_type";`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
