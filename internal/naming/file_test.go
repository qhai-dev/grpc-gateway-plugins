package naming

import "testing"

func TestFileBase(t *testing.T) {
	cases := []struct{ in, want string }{
		{"user/v1/user.proto", "user/v1/user"},
		{"address.proto", "address"},
		{"a/b.proto", "a/b"},
	}
	for _, c := range cases {
		if got := FileBase(c.in); got != c.want {
			t.Errorf("FileBase(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestOutputFile(t *testing.T) {
	o := DefaultOptions()
	if got := o.OutputFile("user/v1/user.proto"); got != "user/v1/user.pb.gw.ts" {
		t.Errorf("OutputFile = %q", got)
	}
}

func TestImportExtensionReplacesSourceExtension(t *testing.T) {
	// NodeNext resolves the emitted specifier against the runtime file, so
	// `address.pb.gw.ts` must become `address.pb.gw.js`, not
	// `address.pb.gw.codegen.js`.
	o := DefaultOptions()
	o.ImportExtension = ".js"

	spec, _, ok := o.ImportPath("user/v1/user.proto", "common/v1/address.proto")
	if !ok {
		t.Fatal("expected an import path")
	}
	if spec != "../../common/v1/address.pb.gw.js" {
		t.Errorf("spec = %q", spec)
	}
}

func TestImportWithoutExtension(t *testing.T) {
	o := DefaultOptions()
	spec, _, _ := o.ImportPath("user/v1/user.proto", "common/v1/address.proto")
	if spec != "../../common/v1/address.pb.gw" {
		t.Errorf("spec = %q", spec)
	}
}

func TestImportSameDirectory(t *testing.T) {
	o := DefaultOptions()
	o.ImportExtension = ".js"
	spec, _, _ := o.ImportPath("user/v1/user.proto", "user/v1/order.proto")
	if spec != "./order.pb.gw.js" {
		t.Errorf("spec = %q", spec)
	}
}

func TestModuleMapBeatsRelativePath(t *testing.T) {
	o := DefaultOptions()
	o.ImportExtension = ".js"
	o.ModuleMap["google/type/money.proto"] = "@acme/grpc-types/google/type/money"

	spec, _, _ := o.ImportPath("user/v1/user.proto", "google/type/money.proto")
	// A package specifier never gets the relative import extension.
	if spec != "@acme/grpc-types/google/type/money" {
		t.Errorf("spec = %q", spec)
	}
}

func TestSkipProto(t *testing.T) {
	o := DefaultOptions()
	for _, p := range []string{
		"google/protobuf/timestamp.proto",
		"google/protobuf/wrappers.proto",
		"google/api/annotations.proto",
		"google/api/http.proto",
	} {
		if !o.SkipProto(p) {
			t.Errorf("SkipProto(%q) = false, want true", p)
		}
	}
	if o.SkipProto("user/v1/user.proto") {
		t.Errorf("SkipProto(user proto) = true, want false")
	}
}

func TestImportAlias(t *testing.T) {
	cases := []struct{ in, want string }{
		{"user/v1/address.proto", "address"},
		{"user-service.proto", "user_service"},
		{"123.proto", "_123"},
		{"class.proto", "class_"},
	}
	for _, c := range cases {
		if got := ImportAlias(c.in); got != c.want {
			t.Errorf("ImportAlias(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestOptionsRejectBigint(t *testing.T) {
	// JSON has no bigint representation, so 64-bit integers are string or number.
	o := DefaultOptions()
	o.LongType = "bigint"
	if err := o.Validate(); err == nil {
		t.Error("expected an error for long_type=bigint")
	}
}

func TestFactoryName(t *testing.T) {
	if got := FactoryName("UserService"); got != "createUserService" {
		t.Errorf("FactoryName = %q", got)
	}
}

func TestNestedNameSeparator(t *testing.T) {
	o := DefaultOptions()
	if got := o.TypeName([]string{"Outer", "Inner"}); got != "Outer_Inner" {
		t.Errorf("TypeName = %q", got)
	}
	o.NestedNameSeparator = "$"
	if got := o.TypeName([]string{"Outer", "Inner"}); got != "Outer$Inner" {
		t.Errorf("TypeName with custom separator = %q", got)
	}
}
