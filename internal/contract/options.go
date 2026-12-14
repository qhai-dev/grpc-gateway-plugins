// Package contract holds the generation contract for the TypeScript plugin: file
// naming, import paths, field naming and the parameters that shape them.
package contract

import (
	"errors"
	"fmt"
	"strings"
)

// ContractVersion is stamped into every generated file header.
const ContractVersion = "v2"

// ErrUnknownParam reports a parameter the contract layer does not own, so the
// calling plugin can try its own parameters before failing.
var ErrUnknownParam = errors.New("unknown parameter")

// Options are the contract parameters. They control the name and import
// specifiers of the generated file.
type Options struct {
	OutputSuffix        string
	ImportExtension     string
	UseProtoNames       bool
	EmptyFiles          string
	LongType            string
	NestedNameSeparator string
	ModuleMap           map[string]string
}

// DefaultOptions returns the documented defaults.
//
// The suffix mirrors protoc-gen-grpc-gateway's .pb.gw.go: a proto maps to
// user/v1/user.pb.gw.ts, which holds the messages and the HTTP client for the
// grpc-gateway routes declared in that proto.
func DefaultOptions() *Options {
	return &Options{
		OutputSuffix:        ".pb.gw.ts",
		EmptyFiles:          "emit",
		LongType:            "string",
		NestedNameSeparator: "_",
		ModuleMap:           map[string]string{},
	}
}

// Set applies one protoc plugin parameter. The bool result reports whether the
// parameter belongs to the contract layer.
func (o *Options) Set(name, value string) (bool, error) {
	switch name {
	case "output_suffix":
		o.OutputSuffix = value
	case "import_extension":
		o.ImportExtension = value
	case "use_proto_names":
		b, err := parseBool(name, value)
		if err != nil {
			return true, err
		}
		o.UseProtoNames = b
	case "empty_files":
		o.EmptyFiles = value
	case "long_type":
		o.LongType = value
	case "nested_name_separator":
		o.NestedNameSeparator = value
	default:
		// M<proto>=<module> is a repeatable mapping, same shape as protoc-gen-go.
		if len(name) > 1 && name[0] == 'M' {
			protoPath := name[1:]
			// protoc-gen-go allows "module;package-name"; a TypeScript module
			// specifier has no package-name part, so it is dropped.
			module, _, _ := strings.Cut(value, ";")
			if module == "" {
				return true, fmt.Errorf("M%s: module path must not be empty", protoPath)
			}
			o.ModuleMap[protoPath] = module
			return true, nil
		}
		return false, ErrUnknownParam
	}
	return true, nil
}

// Validate rejects parameter combinations that would silently break imports.
func (o *Options) Validate() error {
	if o.OutputSuffix == "" {
		return errors.New("output_suffix must not be empty")
	}
	if strings.ContainsAny(o.OutputSuffix, `/\`) {
		return fmt.Errorf("output_suffix %q must not contain a path separator", o.OutputSuffix)
	}
	if o.ImportExtension != "" && !strings.HasPrefix(o.ImportExtension, ".") {
		return fmt.Errorf("import_extension %q must start with %q", o.ImportExtension, ".")
	}
	switch o.EmptyFiles {
	case "emit", "skip":
	default:
		return fmt.Errorf("empty_files must be emit or skip, got %q", o.EmptyFiles)
	}
	switch o.LongType {
	case "string", "number":
	default:
		return fmt.Errorf("long_type must be string or number, got %q", o.LongType)
	}
	if o.NestedNameSeparator == "" {
		return errors.New("nested_name_separator must not be empty")
	}
	return nil
}

func parseBool(name, value string) (bool, error) {
	switch strings.ToLower(value) {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	}
	return false, fmt.Errorf("%s: expected true or false, got %q", name, value)
}
