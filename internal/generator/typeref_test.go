package generator

import (
	"testing"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/codegen"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/model"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/naming"
)

// TestUnknownEnumRendersAsUnknown is the §4.1 regression guard: a failed lookup
// used to render as `null`, which is a valid but wrong type.
func TestUnknownEnumRendersAsUnknown(t *testing.T) {
	r := NewRenderer(naming.DefaultOptions(), codegen.NewFile("// header\n"), "user/v1/user.proto", nil)
	if got := r.Enum(nil); got != "unknown" {
		t.Errorf("Enum(nil) = %q, want unknown", got)
	}
}

// TestNullValueEnumRendersAsNull keeps the documented NullValue mapping while
// the lookup-failure case above stops sharing it.
func TestNullValueEnumRendersAsNull(t *testing.T) {
	r := NewRenderer(naming.DefaultOptions(), codegen.NewFile("// header\n"), "user/v1/user.proto", nil)
	e := &model.Enum{FullName: "google.protobuf.NullValue", TSName: "NullValue"}
	if got := r.Enum(e); got != "null" {
		t.Errorf("Enum(NullValue) = %q, want null", got)
	}
}
