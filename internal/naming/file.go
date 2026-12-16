package naming

import (
	"fmt"
	"path"
	"strings"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/config"
)

// FileBase returns the proto path with the .proto suffix removed. This is the
// single anchor for every output path and import path in the naming.
//
//	user/v1/user.proto -> user/v1/user
func FileBase(protoPath string) string {
	return strings.TrimSuffix(protoPath, ".proto")
}

// OutputSuffix is the fixed suffix of every generated file. It mirrors
// protoc-gen-grpc-gateway's .pb.gw.go: a proto maps to user/v1/user.pb.gw.ts,
// which holds the messages and the HTTP client for the grpc-gateway routes
// declared in that proto.
const OutputSuffix = ".pb.gw.ts"

// OutputFile returns the generated file path for a proto path.
func OutputFile(protoPath string) string {
	return FileBase(protoPath) + OutputSuffix
}

// ImportPath returns the module specifier and namespace alias used to import
// the generated file for targetProto from the file at sourceProto.
//
// It returns ok=false for proto files that must never be generated or imported:
// well-known types are inlined as TypeScript primitives, and the google.api
// descriptors exist only to carry annotations.
func ImportPath(o *config.Options, sourceProto, targetProto string) (spec, alias string, ok bool) {
	if SkipProto(targetProto) {
		return "", "", false
	}
	alias = ImportAlias(targetProto)
	if module, mapped := o.ModuleMap[targetProto]; mapped {
		// Package specifiers never get the relative import extension.
		return module, alias, true
	}
	return relativeImport(o, sourceProto, OutputFile(targetProto)), alias, true
}

// relativeImport builds a relative module specifier.
//
// import_extension exists for NodeNext, where the TypeScript source file
// `address.pb.gw.ts` is imported as `./address.pb.gw.js`: the emitted specifier
// must name the runtime file, not the source file. So only the `.ts` extension
// is replaced, never the whole configured suffix: `user.client.ts` with
// import_extension=.js becomes `user.client.js`, and a naive whole-suffix trim
// would have produced `user.js`.
//
// With an empty import_extension the specifier is extensionless, which is what
// bundler-style resolution (`moduleResolution: bundler`) expects.
func relativeImport(o *config.Options, sourceProto, targetFile string) string {
	target := strings.TrimSuffix(targetFile, ".ts") + o.ImportExtension
	return relativePath(path.Dir(FileBase(sourceProto)+".ts"), target)
}

// relativePath builds a `./`-prefixed relative module specifier from one
// directory to another file.
func relativePath(fromFileDir, target string) string {
	from := splitDir(fromFileDir)
	to := splitDir(path.Dir(target))

	common := 0
	for common < len(from) && common < len(to) && from[common] == to[common] {
		common++
	}

	parts := make([]string, 0, len(from)-common+len(to)-common+1)
	for i := common; i < len(from); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, to[common:]...)
	parts = append(parts, path.Base(target))

	joined := path.Join(parts...)
	// path.Join keeps leading "..", so only prefix "./" for sibling or deeper
	// paths. A specifier like "./../x" is valid but noise.
	if strings.HasPrefix(joined, "..") {
		return joined
	}
	return "./" + joined
}

func splitDir(dir string) []string {
	if dir == "." || dir == "" {
		return nil
	}
	return strings.Split(dir, "/")
}

// ImportAlias derives the namespace import alias from the target proto's base
// name: user/v1/address.proto -> address. Files sharing a base name are
// disambiguated by the plan's import table (codegen.ImportSet) when they are
// both imported into the same output file.
func ImportAlias(protoPath string) string {
	base := strings.TrimSuffix(path.Base(protoPath), ".proto")

	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	alias := b.String()
	if alias == "" || (alias[0] >= '0' && alias[0] <= '9') {
		alias = "_" + alias
	}
	if reservedAliases[alias] {
		alias += "_"
	}
	return alias
}

// reservedAliases cannot be used as an import namespace identifier.
var reservedAliases = map[string]bool{
	"await": true, "break": true, "case": true, "catch": true, "class": true,
	"const": true, "continue": true, "debugger": true, "default": true,
	"delete": true, "do": true, "else": true, "enum": true, "export": true,
	"extends": true, "false": true, "finally": true, "for": true,
	"function": true, "if": true, "implements": true, "import": true,
	"in": true, "instanceof": true, "interface": true, "let": true,
	"new": true, "null": true, "package": true, "private": true,
	"protected": true, "public": true, "return": true, "static": true,
	"super": true, "switch": true, "this": true, "throw": true,
	"true": true, "try": true, "typeof": true, "var": true, "void": true,
	"while": true, "with": true, "yield": true,
}

// SkipProto reports whether a proto file is deliberately outside the generated
// set. Buf with include_imports lists google/protobuf and google/api protos in
// file_to_generate; generating timestamp.pb.gw.ts there would be noise, and the
// types plugin inlines those types anyway.
func SkipProto(protoPath string) bool {
	switch {
	case strings.HasPrefix(protoPath, "google/protobuf/"),
		protoPath == "google/api/annotations.proto",
		protoPath == "google/api/http.proto",
		protoPath == "google/api/httpbody.proto",
		strings.HasPrefix(protoPath, "google/api/"):
		return true
	}
	return false
}

// Header renders the stable file banner. No timestamps, no absolute paths: two
// runs over the same input must produce byte-identical files.
func Header(pluginName, protoPath string) string {
	return fmt.Sprintf(
		"// Code generated by %s. DO NOT EDIT.\n// @grpc-gateway-typescript-contract: %s\n// source: %s\n",
		pluginName, ContractVersion, protoPath,
	)
}
