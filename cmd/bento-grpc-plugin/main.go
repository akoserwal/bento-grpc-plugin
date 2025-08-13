package main

import (
	"context"
	"log"

	"github.com/akoserwal/bento-grpc-plugin/internal/plugin"

	"github.com/warpstreamlabs/bento/public/service"
	// Register all built-in Bento components (inputs, outputs, processors, etc.) so
	// standard config types like generate/stdout are recognized by the CLI.
	_ "github.com/warpstreamlabs/bento/public/components/all"
)

func main() {
	if err := plugin.Register(); err != nil {
		log.Fatalf("register failed: %v", err)
	}
	service.RunCLI(context.Background())
}
