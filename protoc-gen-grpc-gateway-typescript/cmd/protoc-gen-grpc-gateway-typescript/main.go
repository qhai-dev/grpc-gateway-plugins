// Command protoc-gen-grpc-gateway-typescript generates TypeScript types from
// proto messages and enums.
//
// It emits <base>_type.ts next to the source proto path, where <base> is the proto
// path with the .proto suffix removed. Well-known types are inlined as TypeScript
// primitives and google/protobuf/*.proto is never generated, even when Buf is
// configured with include_imports.
package main

import (
	"google.golang.org/protobuf/compiler/protogen"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/gen"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plugin"
)

func main() {
	contractOpts := contract.DefaultOptions()
	pluginOpts := gen.DefaultOptions()

	plugin.Run(contractOpts, pluginOpts, func(p *protogen.Plugin) error {
		return gen.GenerateAll(p, contractOpts, pluginOpts)
	})
}
