package main

import (
	"google.golang.org/protobuf/compiler/protogen"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/generator"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/naming"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plugin"
)

func main() {
	contractOpts := naming.DefaultOptions()
	pluginOpts := generator.DefaultOptions()

	plugin.Run(contractOpts, pluginOpts, func(p *protogen.Plugin) error {
		return generator.GenerateAll(p, contractOpts, pluginOpts)
	})
}
