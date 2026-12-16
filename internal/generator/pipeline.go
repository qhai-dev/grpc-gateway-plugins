// Package generator renders one TypeScript file per proto: its messages and
// enums, then its HTTP client declarations.
package generator

import (
	"fmt"
	"sort"

	"google.golang.org/protobuf/compiler/protogen"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/codegen"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/config"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/model"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plan"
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
func GenerateAll(p *protogen.Plugin, cfg *config.Options) error {
	if err := cfg.Validate(); err != nil {
		return err
	}

	resolved, err := model.NewBuilder(cfg).Build(p)
	if err != nil {
		return err
	}
	plans, err := plan.Build(resolved, cfg)
	if err != nil {
		return err
	}

	types := NewTypesGenerator(cfg)
	var client *ClientGenerator
	if cfg.ClientStyle != "none" {
		client = NewClient(cfg)
	}

	emitted := map[string]bool{}
	emit := func(name, content string) error {
		if emitted[name] {
			return fmt.Errorf("output file %q would be written twice", name)
		}
		emitted[name] = true
		out := p.NewGeneratedFile(name, goImportPath())
		_, err := out.Write([]byte(content))
		return err
	}

	for _, fp := range plans.Files {
		f := fp.Model
		if cfg.EmptyFiles == "skip" && f.IsEmpty() {
			continue
		}

		file, render := types.Generate(fp)

		body := ""
		if client != nil {
			body = client.Generate(fp, render)
		}

		if err := checkReservedNames(fp, cfg); err != nil {
			return err
		}

		writeSections(file, fp, body)
		if err := emit(fp.OutputFile, file.WriteString()); err != nil {
			return err
		}
	}
	return nil
}

// writeSections assembles the final file from the plan: type declarations, the
// JsonValue alias they may reference, the transport and path helpers in their
// fixed order, then the client body. Blank lines separate sections only when
// the preceding section is non-empty.
func writeSections(file *codegen.File, fp *plan.FilePlan, body string) {
	if fp.HasHelper(codegen.HelperJSONValue) {
		if !file.Empty() {
			file.P("")
		}
		codegen.WriteHelper(file, codegen.HelperJSONValue)
	}
	if body == "" {
		return
	}
	if !file.Empty() {
		file.P("")
	}
	for _, kind := range fp.Helpers {
		if kind == codegen.HelperJSONValue {
			continue
		}
		codegen.WriteHelper(file, kind)
		file.P("")
	}
	file.PVerbatim(body)
}

// checkReservedNames fails generation when a proto declaration would shadow a
// fixed helper of the same name. The helper names cannot move, and a duplicate
// declaration is a TypeScript compile error, so the proto has to rename its
// declaration instead of silently producing a broken file.
func checkReservedNames(fp *plan.FilePlan, cfg *config.Options) error {
	f := fp.Model
	reserved := fp.ReservedNames()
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
		declared[svc.Name] = true
		declared[svc.FactoryName] = true
		if cfg.ClientStyle == "functions" {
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
