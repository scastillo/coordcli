package main

import (
	"context"
	"io"
	"os"

	"charm.land/fang/v2"
	"github.com/scastillo/coord-cli/cmd"
	"github.com/scastillo/coord-cli/internal/output"
)

var version = "dev"

func main() {
	root := cmd.NewRootCmd()
	// Suppress fang/cobra's error formatting — we handle errors ourselves
	// via output.EmitError, which respects JSON/human mode and emits a
	// stable error code agents can branch on.
	root.SetErr(io.Discard)
	if err := fang.Execute(
		context.Background(),
		root,
		fang.WithVersion(version),
	); err != nil {
		output.EmitError(err)
		os.Exit(1)
	}
}
