// Package generator renders one TypeScript file per proto: its messages and
// enums, then its HTTP client declarations.
package generator

import (
	"fmt"
	"sort"

	"google.golang.org/protobuf/compiler/protogen"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/data"
)

const pluginName = "protoc-gen-grpc-gateway-typescript"

// goImportPath satisfies protogen's import-path bookkeeping. TypeScript output
// has no Go package, and the path is only used to detect two generators writing
// the same Go file, which cannot happen here because this plugin writes one
// file per proto.
func goImportPath() protogen.GoImportPath {
	return protogen.GoImportPath("grpc.gateway.typescript/types")
}

// GenerateAll renders one file per requested proto. The file holds the messages
// and enums, and, unless client_style=none, the HTTP client for every service in
// that proto. The fixed HttpRequest contract is declared in each file, so there
// is no shared runtime module to generate or import.
//
// A method without a google.api.http rule is skipped with a comment unless
// strict_http=true, and a streaming method is skipped with a comment in v1.
//
// With empty_files=skip, protos that declare no messages, enums or services
// produce no output at all; the default emit keeps a header-only file so Bazel
// can declare outputs ahead of time.
func GenerateAll(p *protogen.Plugin, c *contract.Options, opts *Options) error {
	if err := opts.Validate(); err != nil {
		return err
	}

	model, err := data.NewBuilder(c, opts.BuildOptions()).Build(p)
	if err != nil {
		return err
	}

	types := NewTypesGenerator(c, opts)
	var client *ClientGenerator
	if opts.ClientStyle != "none" {
		client = NewClient(opts)
	}

	emitted := map[string]bool{}
	emit := func(name, content string) error {
		if emitted[name] {
			return fmt.Errorf("output file %q would be written twice; change output_suffix", name)
		}
		emitted[name] = true
		out := p.NewGeneratedFile(name, goImportPath())
		_, err := out.Write([]byte(content))
		return err
	}

	for _, f := range model.Files {
		if c.EmptyFiles == "skip" && f.IsEmpty() {
			continue
		}

		file, render := types.Generate(f)

		body := ""
		if client != nil {
			body = client.Generate(f, render)
		}

		if err := checkReservedNames(f, reservedNames(render, client, body), opts); err != nil {
			return err
		}

		// The alias follows the declarations that use it. A type alias may be
		// referenced before its declaration, so this placement is only for
		// readability.
		if render.WritesJSONAlias() {
			if !file.Empty() {
				file.P("")
			}
			render.WriteJSONAlias()
		}

		if body != "" {
			if !file.Empty() {
				file.P("")
			}
			if client.WroteMethod() {
				WriteTransportTypes(file)
				file.P("")
			}
			if client.NeedsEncodePathSegments() {
				file.PVerbatim(encodePathSegmentsHelper)
				file.P("")
			}
			file.PVerbatim(body)
		}

		if err := emit(c.OutputFile(f.ProtoPath), file.WriteString()); err != nil {
			return err
		}
	}
	return nil
}

// reservedNames lists the identifiers the generated preamble declares in a
// file, so checkReservedNames can reject a proto declaration that would collide
// with one.
func reservedNames(render *Renderer, client *ClientGenerator, body string) map[string]bool {
	reserved := map[string]bool{}
	if render.WritesJSONAlias() {
		reserved["JsonValue"] = true
	}
	if body == "" || client == nil {
		return reserved
	}
	if client.WroteMethod() {
		reserved["HttpRequest"] = true
		reserved["HttpRequestOptions"] = true
		reserved["HttpCallOptions"] = true
	}
	if client.NeedsEncodePathSegments() {
		reserved["encodePathSegments"] = true
	}
	return reserved
}

// checkReservedNames fails generation when a proto declaration would shadow a
// fixed helper of the same name. The helper names cannot move, and a duplicate
// declaration is a TypeScript compile error, so the proto has to rename its
// declaration instead of silently producing a broken file.
func checkReservedNames(f *data.File, reserved map[string]bool, opts *Options) error {
	if len(reserved) == 0 {
		return nil
	}

	declared := map[string]bool{}
	for _, m := range allMessages(f.Messages) {
		declared[m.TSName] = true
	}
	for _, e := range allEnums(f) {
		declared[e.TSName] = true
	}
	for _, svc := range f.Services {
		declared[svc.ClientName] = true
		declared[svc.FactoryName] = true
		if opts.ClientStyle == "functions" {
			for _, m := range svc.Methods {
				for _, b := range m.Bindings {
					declared[b.ClientName] = true
				}
			}
		}
	}

	names := make([]string, 0, len(reserved))
	for name := range reserved {
		names = append(names, name)
	}
	// Sorted so a proto with several collisions always reports the same one.
	sort.Strings(names)
	for _, name := range names {
		if declared[name] {
			return fmt.Errorf(
				"%s: declaration %q collides with a generated helper of the same name; rename it in the proto",
				f.ProtoPath, name,
			)
		}
	}
	return nil
}
