// Package config owns every generator parameter. One Options value is parsed,
// validated and consumed by the plugin, naming, model and generator; no other
// package keeps a second copy of a parameter.
package config

import (
	"fmt"
	"strings"
)

// Options are all protoc plugin parameters, contract and rendering together.
type Options struct {
	// Contract parameters: names and import specifiers of generated files.
	ImportExtension     string
	UseProtoNames       bool
	EmptyFiles          string
	LongType            string
	NestedNameSeparator string
	ModuleMap           map[string]string

	// Rendering parameters: shape of the emitted TypeScript.
	EnumStyle          string // union | const | enum
	OneofStyle         string // union | flat
	EmitComment        bool
	ClientStyle        string // factory | functions | none
	AdditionalBindings string // methods | ignore
	StrictHTTP         bool
	Streaming          string // skip | error

	seen map[string]bool
}

// Default returns the documented defaults.
func Default() *Options {
	return &Options{
		EmptyFiles:          "emit",
		LongType:            "string",
		NestedNameSeparator: "_",
		ModuleMap:           map[string]string{},
		EnumStyle:           "union",
		OneofStyle:          "union",
		EmitComment:         true,
		ClientStyle:         "factory",
		AdditionalBindings:  "methods",
		Streaming:           "skip",
		seen:                map[string]bool{},
	}
}

// Set is a protogen ParamFunc: it applies one parameter and rejects unknown
// names and repeated non-repeatable parameters.
func (o *Options) Set(name, value string) error {
	if len(name) > 1 && name[0] == 'M' {
		return o.setModule(name[1:], value)
	}
	if o.seen == nil {
		o.seen = map[string]bool{}
	}
	if o.seen[name] {
		// protogen concatenates flags from buf.gen.yaml, so a repeated
		// non-repeatable parameter is a configuration mistake worth reporting.
		return fmt.Errorf("parameter %q given more than once", name)
	}

	switch name {
	case "import_extension":
		o.ImportExtension = value
	case "use_proto_names":
		b, err := parseBool(value)
		if err != nil {
			return fmt.Errorf("use_proto_names: %w", err)
		}
		o.UseProtoNames = b
	case "empty_files":
		o.EmptyFiles = value
	case "long_type":
		o.LongType = value
	case "nested_name_separator":
		o.NestedNameSeparator = value
	case "enum_style":
		o.EnumStyle = value
	case "oneof_style":
		o.OneofStyle = value
	case "emit_comments":
		b, err := parseBool(value)
		if err != nil {
			return fmt.Errorf("emit_comments: %w", err)
		}
		o.EmitComment = b
	case "client_style":
		o.ClientStyle = value
	case "additional_bindings":
		o.AdditionalBindings = value
	case "strict_http":
		b, err := parseBool(value)
		if err != nil {
			return fmt.Errorf("strict_http: %w", err)
		}
		o.StrictHTTP = b
	case "streaming":
		o.Streaming = value
	default:
		return fmt.Errorf("unknown parameter %q", name)
	}
	o.seen[name] = true
	return nil
}

// setModule records one M<proto>=<module> mapping. M is repeatable, so the same
// proto may be mapped twice; the last value wins, matching protoc-gen-go.
func (o *Options) setModule(protoPath, value string) error {
	// protoc-gen-go allows "module;package-name"; a TypeScript module
	// specifier has no package-name part, so it is dropped.
	module, _, _ := strings.Cut(value, ";")
	if module == "" {
		return fmt.Errorf("M%s: module path must not be empty", protoPath)
	}
	if o.ModuleMap == nil {
		o.ModuleMap = map[string]string{}
	}
	o.ModuleMap[protoPath] = module
	return nil
}

// ApplyModuleMappings records the user's M<proto>=<module> parameters from the
// raw CodeGeneratorRequest parameter string. It must run before protogen parses
// the request, because protogen consumes the mappings and never forwards them
// to ParamFunc. Call it before prepareRequest so the synthetic M entries
// prepareRequest adds for protos without option go_package are not mistaken for
// user mappings.
func (o *Options) ApplyModuleMappings(parameter string) error {
	for _, item := range strings.Split(parameter, ",") {
		if item == "" {
			continue
		}
		name, value, _ := strings.Cut(item, "=")
		if len(name) < 2 || name[0] != 'M' {
			continue
		}
		if err := o.setModule(name[1:], value); err != nil {
			return err
		}
	}
	return nil
}

// Validate rejects unsupported values and combinations.
func (o *Options) Validate() error {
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
		return fmt.Errorf("nested_name_separator must not be empty")
	}

	switch o.EnumStyle {
	case "union", "const", "enum":
	default:
		return fmt.Errorf("enum_style must be union, const or enum, got %q", o.EnumStyle)
	}
	switch o.OneofStyle {
	case "union", "flat":
	default:
		return fmt.Errorf("oneof_style must be union or flat, got %q", o.OneofStyle)
	}
	switch o.ClientStyle {
	case "factory", "functions", "none":
	default:
		return fmt.Errorf("client_style must be factory, functions or none, got %q", o.ClientStyle)
	}
	switch o.AdditionalBindings {
	case "methods", "ignore":
	default:
		return fmt.Errorf("additional_bindings must be methods or ignore, got %q", o.AdditionalBindings)
	}
	switch o.Streaming {
	case "skip", "error":
	default:
		return fmt.Errorf("streaming must be skip or error, got %q", o.Streaming)
	}
	return nil
}

func parseBool(value string) (bool, error) {
	switch strings.ToLower(value) {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	}
	return false, fmt.Errorf("expected true or false, got %q", value)
}
