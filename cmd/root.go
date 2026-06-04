package cmd

import (
	"context"
	"os"

	"github.com/scastillo/coord-cli/internal/api"
	"github.com/scastillo/coord-cli/internal/config"
	"github.com/scastillo/coord-cli/internal/output"
	"github.com/spf13/cobra"
)

// ctxOf returns the command's context, falling back to a background context so
// callers can always pass a non-nil context to the HTTP layer.
func ctxOf(cmd *cobra.Command) context.Context {
	if c := cmd.Context(); c != nil {
		return c
	}
	return context.Background()
}

// wrapRunE routes a command's error through output.EmitError so every failure
// is a structured, coded envelope in JSON mode (PRA8) and colored prose on a
// human terminal — then exits non-zero.
func wrapRunE(fn func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if err := fn(cmd, args); err != nil {
			output.EmitError(err)
			os.Exit(1)
		}
		return nil
	}
}

var (
	cfg    *config.Config
	client *api.Client
)

func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "coord",
		Short: "Agent-first CLI for the Coordinadora shipping API",
		Long: "Create Coordinadora shipping guides (Guía Estándar and Guía RCE) from the terminal or an AI agent.\n" +
			"Designed for both human and agent usage — JSON-by-default when piped, --dry-run on every mutation,\n" +
			"raw --json passthrough, field masks, and stable error codes.\n\n" +
			"Run 'coord schema' for machine-readable command introspection.",
		SilenceErrors: true,
		SilenceUsage:  true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			cfg = config.Load()
			if err := cfg.Validate(); err != nil {
				// Operator config, not agent input — but fail fast with a code.
				return api.NewValidationError(api.ErrCodeInvalidConfig, err.Error())
			}
			client = api.New(cfg)
			return nil
		},
	}

	root.AddCommand(
		newLoginCmd(),
		newAuthCmd(),
		newGuiaCmd(),
		newSchemaCmd(),
		newMcpCmd(),
	)

	return root
}
