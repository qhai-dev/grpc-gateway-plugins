// Package params parses protoc plugin parameters for the types generator.
//
// The package lives in its own directory so the plugin binaries and their tests
// share exactly one parsing path: a parameter that is accepted in a test but
// rejected (or silently ignored) in production would otherwise be invisible.
package params

import (
	"errors"
	"fmt"
	"strings"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
)

// Setter is implemented by each plugin's own options struct.
type Setter interface {
	// Set applies one parameter, reporting whether it belongs to the plugin.
	Set(name, value string) (bool, error)
}

// Params is a protogen ParamFunc that routes each parameter to the contract
// layer or to the plugin's own options.
type Params struct {
	contract *contract.Options
	plugin   Setter
	seen     map[string]bool
}

// New binds contract and plugin parameters together.
func New(c *contract.Options, plugin Setter) *Params {
	return &Params{contract: c, plugin: plugin, seen: map[string]bool{}}
}

// Set is passed to protogen.Options as ParamFunc.
//
// protogen never routes M<proto>=<module> here: it intercepts every M parameter
// itself (protogen.go, "default: if param[0] == 'M'"), so Run must record those
// mappings from the raw request parameter via ApplyModuleMappings before
// protogen.Options.New. Keeping the M parser out of Set makes that split
// explicit: a mapping that only arrives here was a bug, not a feature.
func (p *Params) Set(name, value string) error {
	if p.seen[name] {
		// protogen concatenates flags from buf.gen.yaml, so a repeated
		// non-repeatable parameter is a configuration mistake worth reporting.
		return fmt.Errorf("parameter %q given more than once", name)
	}

	handled, err := p.contract.Set(name, value)
	if err != nil && !errors.Is(err, contract.ErrUnknownParam) {
		return err
	}
	if !handled {
		handled, err = p.plugin.Set(name, value)
		if err != nil {
			return err
		}
	}
	if !handled {
		return fmt.Errorf("unknown parameter %q", name)
	}
	p.seen[name] = true
	return nil
}

// ApplyModuleMappings records the user's M<proto>=<module> parameters from the
// raw CodeGeneratorRequest parameter string. It must run before protogen parses
// the request, because protogen consumes the mappings and never forwards them to
// ParamFunc. Call it before request.Prepare so the synthetic M entries Prepare
// adds for protos without option go_package are not mistaken for user mappings.
//
// M is repeatable, so the same proto may be mapped twice; the last value wins,
// matching protoc-gen-go.
func (p *Params) ApplyModuleMappings(parameter string) error {
	for _, item := range strings.Split(parameter, ",") {
		if item == "" {
			continue
		}
		name, value, _ := strings.Cut(item, "=")
		if len(name) < 2 || name[0] != 'M' {
			continue
		}
		if _, err := p.contract.Set(name, value); err != nil {
			return err
		}
	}
	return nil
}
