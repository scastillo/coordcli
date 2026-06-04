package cmd

import (
	"fmt"
	"os"

	"github.com/scastillo/coord-cli/internal/api"
	"github.com/scastillo/coord-cli/internal/output"
	"github.com/spf13/cobra"
)

func newLoginCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "Mint a fresh access token via client_credentials and cache it",
		Long: "Performs the OAuth2 client_credentials grant using COORD_CLIENT_ID and\n" +
			"COORD_CLIENT_SECRET (HTTP Basic Auth) and caches the resulting bearer token\n" +
			"(~1h TTL) at COORD_TOKEN_FILE. Non-interactive — safe for CI and agents.\n\n" +
			"If COORD_TOKEN is set, that pre-minted bearer is used directly and no grant is performed.",
		RunE: wrapRunE(func(cmd *cobra.Command, args []string) error {
			if tok := os.Getenv("COORD_TOKEN"); tok != "" {
				if output.IsJSON() {
					output.PrintJSON(map[string]any{"ok": true, "source": "env:COORD_TOKEN", "minted": false})
				} else {
					output.Green("Using COORD_TOKEN from environment (no grant performed).")
				}
				return nil
			}
			tr, err := client.FetchToken(ctxOf(cmd))
			if err != nil {
				return err
			}
			if err := cfg.SaveToken(tr.AccessToken, tr.ExpiresIn); err != nil {
				return api.NewValidationError(api.ErrCodeCacheWrite, "failed to cache token: "+err.Error())
			}
			if output.IsJSON() {
				output.PrintJSON(map[string]any{
					"ok":         true,
					"source":     "client_credentials",
					"minted":     true,
					"token_type": tr.TokenType,
					"expires_in": tr.ExpiresIn,
				})
			} else {
				output.Green(fmt.Sprintf("Token obtained (type %s, expires in %ds). Cached at %s.",
					tr.TokenType, tr.ExpiresIn, cfg.TokenFile))
			}
			return nil
		}),
	}
}

func newAuthCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "auth",
		Short: "Check whether a usable access token is available",
		Long: "Resolves a token using the documented precedence (COORD_TOKEN env →\n" +
			"cached file → mint via client_credentials) and reports the result without\n" +
			"creating any guide. Never prints the token itself.",
		RunE: wrapRunE(func(cmd *cobra.Command, args []string) error {
			source := "none"
			if os.Getenv("COORD_TOKEN") != "" {
				source = "env:COORD_TOKEN"
			} else if cfg.HasClientCreds() {
				source = "client_credentials"
			}

			if err := client.EnsureAuth(ctxOf(cmd)); err != nil {
				return err
			}

			if output.IsJSON() {
				output.PrintJSON(map[string]any{
					"ok":            true,
					"authenticated": client.Token() != "",
					"source":        source,
					"base_url":      cfg.APIBaseURL,
				})
			} else {
				fmt.Printf("Authenticated via %s against %s\n", source, cfg.APIBaseURL)
			}
			return nil
		}),
	}
}
