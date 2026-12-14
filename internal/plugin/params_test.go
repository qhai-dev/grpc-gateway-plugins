package plugin

import (
	"testing"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
)

// rejectSetter owns no parameters, so anything routed to it is a bug.
type rejectSetter struct{}

func (rejectSetter) Set(string, string) (bool, error) { return false, nil }

// TestApplyModuleMappings covers the pre-protogen M pass: only M entries are
// recorded, and protoc-gen-go's optional package-name suffix is dropped.
func TestApplyModuleMappings(t *testing.T) {
	c := contract.DefaultOptions()
	p := newParamSet(c, rejectSetter{})

	err := p.applyModuleMappings("import_extension=.js,Mfoo/v1/foo.proto=@acme/foo;foopkg,Mbar/v1/bar.proto=./bar")
	if err != nil {
		t.Fatalf("applyModuleMappings: %v", err)
	}
	if got := c.ModuleMap["foo/v1/foo.proto"]; got != "@acme/foo" {
		t.Errorf("ModuleMap[foo] = %q, want @acme/foo", got)
	}
	if got := c.ModuleMap["bar/v1/bar.proto"]; got != "./bar" {
		t.Errorf("ModuleMap[bar] = %q, want ./bar", got)
	}
	if len(c.ModuleMap) != 2 {
		t.Errorf("ModuleMap has %d entries, want 2: %v", len(c.ModuleMap), c.ModuleMap)
	}
	if c.ImportExtension != "" {
		t.Error("non-M parameters must not be applied by applyModuleMappings")
	}
}

func TestApplyModuleMappingsRejectsEmptyModule(t *testing.T) {
	p := newParamSet(contract.DefaultOptions(), rejectSetter{})
	if err := p.applyModuleMappings("Mfoo.proto="); err == nil {
		t.Error("expected an error for an empty module")
	}
}
