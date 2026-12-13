// Command protoc-gen-grpc-gateway-typescript generates TypeScript types and
// google.api.http HTTP clients from proto.
//
// It emits <base>.pb.ts (messages and enums) and <base>.pb.gw.ts (HTTP client)
// next to the source proto path, where <base> is the proto path with the .proto
// suffix removed. Each client file declares the fixed Request contract itself,
// so no shared runtime module is generated. Well-known types are inlined as
// TypeScript primitives and google/protobuf/*.proto is never generated, even
// when Buf is configured with include_imports.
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
