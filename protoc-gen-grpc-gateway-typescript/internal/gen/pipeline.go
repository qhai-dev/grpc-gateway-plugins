package gen

import (
	"fmt"

	"google.golang.org/protobuf/compiler/protogen"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/ir"
)

// goImportPath satisfies protogen's import-path bookkeeping. TypeScript output
// has no Go package, and the path is only used to detect two generators writing
// the same Go file, which cannot happen here because this plugin writes one
// file per proto.
func goImportPath() protogen.GoImportPath {
	return protogen.GoImportPath("grpc.gateway.typescript/types")
}

// GenerateAll renders, for every requested proto, a types file and — unless
// client_style=none — a self-contained HTTP client file. Each client file
// declares the fixed Request/RequestOptions contract itself, so there is no
// shared runtime module to generate or import.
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

	model, err := ir.NewBuilder(c, opts.BuildOptions()).Build(p)
	if err != nil {
		return err
	}

	types := New(c, opts)
	var client *ClientGenerator
	if opts.ClientStyle != "none" {
		client = NewClient(c, opts)
	}

	emitted := map[string]bool{}
	emit := func(name, content string) error {
		if emitted[name] {
			return fmt.Errorf(
				"output file %q would be written twice; change types_suffix or client_suffix",
				name,
			)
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

		content, err := types.Generate(f)
		if err != nil {
			return fmt.Errorf("%s: %w", f.ProtoPath, err)
		}
		if err := emit(c.TypesFile(f.ProtoPath), content); err != nil {
			return err
		}

		if client == nil {
			continue
		}
		content, err = client.Generate(f)
		if err != nil {
			return fmt.Errorf("%s: %w", f.ProtoPath, err)
		}
		if content == "" {
			continue
		}
		if err := emit(c.ClientFile(f.ProtoPath), content); err != nil {
			return err
		}
	}
	return nil
}
