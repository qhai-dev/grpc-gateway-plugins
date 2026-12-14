// Command protoc-gen-grpc-gateway-typescript generates TypeScript types and
// google.api.http HTTP clients from proto.
//
// It emits one <base>.pb.gw.ts next to the source proto path, where <base> is the
// proto path with the .proto suffix removed. The file holds the messages and
// enums and, when the proto declares services, the HTTP client for them. It
// declares the fixed HttpRequest contract itself, so no shared runtime module is
// generated. Well-known types are inlined as TypeScript primitives and
// google/protobuf/*.proto is never generated, even when Buf is configured with
// include_imports.
package main

import (
	"google.golang.org/protobuf/compiler/protogen"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/generator"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plugin"
)

func main() {
	contractOpts := contract.DefaultOptions()
	pluginOpts := generator.DefaultOptions()

	plugin.Run(contractOpts, pluginOpts, func(p *protogen.Plugin) error {
		return generator.GenerateAll(p, contractOpts, pluginOpts)
	})
}
