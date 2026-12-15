package generator

import (
	"fmt"
	"strings"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/model"
)

// Options are the plugin-specific rendering parameters.
type Options struct {
	EnumStyle   string // union | const | enum
	OneofStyle  string // union | flat
	EmitComment bool

	// ClientStyle is "factory", "functions" or "none".
	ClientStyle string
	// AdditionalBindings is "methods" or "ignore".
	AdditionalBindings string
	// StrictHTTP errors on methods without a google.api.http rule.
	StrictHTTP bool
	// Streaming is "skip" or "error". v1 has no streaming renderer.
	Streaming string
}

// DefaultOptions returns the documented defaults.
func DefaultOptions() *Options {
	return &Options{
		EnumStyle:          "union",
		OneofStyle:         "union",
		EmitComment:        true,
		ClientStyle:        "factory",
		AdditionalBindings: "methods",
		Streaming:          "skip",
	}
}

// Set applies one plugin parameter, reporting whether it belongs to this plugin.
func (o *Options) Set(name, value string) (bool, error) {
	switch name {
	case "enum_style":
		o.EnumStyle = value
	case "oneof_style":
		o.OneofStyle = value
	case "emit_comments":
		b, err := parseBool(value)
		if err != nil {
			return true, fmt.Errorf("emit_comments: %w", err)
		}
		o.EmitComment = b
	case "client_style":
		o.ClientStyle = value
	case "additional_bindings":
		o.AdditionalBindings = value
	case "strict_http":
		b, err := parseBool(value)
		if err != nil {
			return true, fmt.Errorf("strict_http: %w", err)
		}
		o.StrictHTTP = b
	case "streaming":
		o.Streaming = value
	default:
		return false, nil
	}
	return true, nil
}

// Validate rejects unsupported values.
func (o *Options) Validate() error {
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

// BuildOptions exposes the model options implied by these parameters.
func (o *Options) BuildOptions() model.BuildOptions {
	return model.BuildOptions{
		Services:           o.ClientStyle != "none",
		AdditionalBindings: o.AdditionalBindings,
		StrictHTTP:         o.StrictHTTP,
		Streaming:          o.Streaming,
	}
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
