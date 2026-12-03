package gen

import (
	"fmt"

	"google.golang.org/protobuf/compiler/protogen"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/ir"
)

// goImportPath satisfies protogen's import-path bookkeeping. TypeScript output
// has no Go package, and the path is only used to detect two generators writing
// the same Go file, which cannot happen across the three plugins because each
// writes its own suffix.
func goImportPath() protogen.GoImportPath {
	return protogen.GoImportPath("grpc.gateway.typescript/types")
}

// GenerateAll renders one types file per requested proto into p.
//
// Services and their google.api.http rules are deliberately not resolved: this
// plugin emits types only, and a malformed annotation on an RPC must not fail a
// types-only run (docs/buf-plugin-guide-review.md §3.3).
//
// With empty_files=skip, protos that declare no messages or enums produce no
// output at all; the default emit keeps a header-only file so Bazel can declare
// outputs ahead of time (CONTRACT.md, docs/v1.md §2.3).
func GenerateAll(p *protogen.Plugin, c *contract.Options, opts *Options) error {
	if err := opts.Validate(); err != nil {
		return err
	}

	model, err := ir.NewBuilder(c, ir.BuildOptions{SkipServices: true}).Build(p)
	if err != nil {
		return err
	}

	generator := New(c, opts)
	for _, f := range model.Files {
		if c.EmptyFiles == "skip" && f.IsEmpty() {
			continue
		}
		content, err := generator.Generate(f)
		if err != nil {
			return fmt.Errorf("%s: %w", f.ProtoPath, err)
		}
		out := p.NewGeneratedFile(c.TypesFile(f.ProtoPath), goImportPath())
		if _, err := out.Write([]byte(content)); err != nil {
			return err
		}
	}
	return nil
}
