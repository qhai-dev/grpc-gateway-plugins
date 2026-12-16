package main

import (
	"google.golang.org/protobuf/compiler/protogen"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/config"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/generator"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plugin"
)

func main() {
	cfg := config.Default()

	plugin.Run(cfg, func(p *protogen.Plugin) error {
		return generator.GenerateAll(p, cfg)
	})
}
