package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/scastillo/coord-cli/internal/api"
	"github.com/scastillo/coord-cli/internal/config"
	"github.com/spf13/cobra"
)

// `coord mcp` exposes the same operations as the CLI over the Model Context
// Protocol (stdio), realizing PRA9: one binary, many surfaces. Each tool
// delegates to the exact same internal/api code the CLI uses, and tool
// descriptions are pulled from commandSchemas — the single source of truth that
// also backs `coord schema` (P9). A fresh api.Client is built per call so the
// token cache/expiry logic stays correct across a long-lived server session.

// ─── tool input schemas (the `jsonschema` tags become the MCP input schema) ──

type mcpGuiaInput struct {
	Contenido      string           `json:"contenido" jsonschema:"Physical description of the goods (required)"`
	Valoracion     string           `json:"valoracion" jsonschema:"Total declared value in local currency, as a string e.g. \"151\" (required)"`
	Detalle        []map[string]any `json:"detalle" jsonschema:"Packages (non-empty). Each: pesoReal,largo,ancho,alto as cm/kg strings; unidades and ubl ints (ubl=0); referencia; valorDeclarado int"`
	Remitente      map[string]any   `json:"remitente" jsonschema:"datosRemitente object with role-suffixed fields: nombreRemitente, direccionRemitente, codigoPostalRemitente (Mexico) or codigoCiudadRemitente (Colombia DANE), indicativoRemitente, celularRemitente, correoRemitente (required)"`
	Destinatario   map[string]any   `json:"destinatario" jsonschema:"datosDestinatario object with role-suffixed fields (required)"`
	TipoProducto   string           `json:"tipoProducto,omitempty" jsonschema:"Cargo category 0 or 4 (default 4)"`
	QuienPagaEnvio string           `json:"quienPagaEnvio,omitempty" jsonschema:"Freight payer: 1 Remitente (sender pays) or 2 Destinatario; default 1"`
	Observaciones  string           `json:"observaciones,omitempty"`
	ReferenciaGuia string           `json:"referenciaGuia,omitempty"`
	CodigoPais     int              `json:"codigoPais,omitempty" jsonschema:"Country ISO-3166 numeric: 484 Mexico or 170 Colombia; default from env (484)"`
	Identificacion string           `json:"identificacion,omitempty" jsonschema:"Contract holder RFC/NIT (default from env)"`
	IDProceso      int              `json:"idProceso,omitempty" jsonschema:"Logistics process id (default from env)"`
	// RCE only — ignored by guia_estandar, required by guia_rce.
	ValorRecaudar     int64  `json:"valorRecaudar,omitempty" jsonschema:"RCE only: amount to collect from recipient on delivery (>0)"`
	ReferenciaRecaudo string `json:"referenciaRecaudo,omitempty" jsonschema:"RCE only: collection reference"`
	DryRun            bool   `json:"dryRun,omitempty" jsonschema:"If true, validate+resolve the payload but do NOT create the guide (creating is billable)"`
}

type mcpCreateInput struct {
	Body   map[string]any `json:"body" jsonschema:"Full create-guide request body, verbatim. Missing identity fields (identificacion, idProceso, divisionCliente, codigoPais, tipoCuenta, usuario, fuente, tipoGuia) are filled from env. nivelServicio 22 requires valorRecaudar+referenciaRecaudo."`
	DryRun bool           `json:"dryRun,omitempty" jsonschema:"Validate+resolve without creating"`
}

type mcpNumeroInput struct {
	NumeroGuia string `json:"numeroGuia" jsonschema:"The guide number (required)"`
}

type mcpAnularInput struct {
	NumeroGuia string `json:"numeroGuia" jsonschema:"The guide number to cancel (required)"`
	Confirm    bool   `json:"confirm,omitempty" jsonschema:"Must be true to actually cancel — destructive. Ignored when dryRun is true."`
	DryRun     bool   `json:"dryRun,omitempty" jsonschema:"Preview the cancellation without performing it"`
}

func newMcpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run an MCP server (stdio) exposing coord's commands as typed tools",
		Long: "Starts a Model Context Protocol server over stdio. Every guide operation is\n" +
			"exposed as a typed tool with a generated JSON Schema. Auth uses the same\n" +
			"environment variables as the CLI (COORD_CLIENT_ID/SECRET or COORD_TOKEN).",
		RunE: func(cmd *cobra.Command, args []string) error {
			srv := mcp.NewServer(&mcp.Implementation{Name: "coord", Version: "dev"}, nil)

			mcp.AddTool(srv, &mcp.Tool{
				Name:        "guia_estandar",
				Description: descOf("guia estandar") + " Inputs mirror the CLI; identity fields default from env.",
			}, handleEstandar)

			mcp.AddTool(srv, &mcp.Tool{
				Name:        "guia_rce",
				Description: descOf("guia rce") + " Requires valorRecaudar (>0) and referenciaRecaudo.",
			}, handleRCE)

			mcp.AddTool(srv, &mcp.Tool{
				Name:        "guia_create",
				Description: descOf("guia create"),
			}, handleCreate)

			mcp.AddTool(srv, &mcp.Tool{
				Name:        "guia_consultar",
				Description: descOf("guia consultar"),
			}, handleConsultar)

			mcp.AddTool(srv, &mcp.Tool{
				Name:        "guia_anular",
				Description: descOf("guia anular") + " Pass confirm:true to actually cancel (or dryRun:true to preview).",
			}, handleAnular)

			mcp.AddTool(srv, &mcp.Tool{
				Name:        "auth_status",
				Description: "Check whether a usable access token is available. Never returns the token itself.",
			}, handleAuthStatus)

			// A client disconnect (stdin EOF) or a cancelled context is a clean
			// shutdown for a stdio server — not an error to report on stdout.
			if err := srv.Run(ctxOf(cmd), &mcp.StdioTransport{}); err != nil &&
				!errors.Is(err, io.EOF) && !errors.Is(err, context.Canceled) {
				return err
			}
			return nil
		},
	}
}

// descOf returns a command's one-line description from the shared schema map.
func descOf(name string) string {
	if m, ok := commandSchemas[name].(map[string]any); ok {
		if d, ok := m["description"].(string); ok {
			return d
		}
	}
	return ""
}

// ─── handlers (thin adapters over internal/api) ──────────────────────────────

func handleEstandar(ctx context.Context, _ *mcp.CallToolRequest, in mcpGuiaInput) (*mcp.CallToolResult, any, error) {
	localCfg := cfgWithOverrides(in)
	p := paramsFromMCP(in)
	p.NivelServicio = api.NivelEstandar
	return submitMCP(ctx, localCfg, api.BuildGuia(p, localCfg), in.DryRun)
}

func handleRCE(ctx context.Context, _ *mcp.CallToolRequest, in mcpGuiaInput) (*mcp.CallToolResult, any, error) {
	if in.ValorRecaudar <= 0 {
		return mcpErr(api.NewValidationError(api.ErrCodeRecaudoRequired, "valorRecaudar must be a positive amount for an RCE guide"))
	}
	if in.ReferenciaRecaudo == "" {
		return mcpErr(api.NewValidationError(api.ErrCodeRecaudoRequired, "referenciaRecaudo is required for an RCE guide"))
	}
	localCfg := cfgWithOverrides(in)
	p := paramsFromMCP(in)
	p.NivelServicio = api.NivelRCE
	v, r := in.ValorRecaudar, in.ReferenciaRecaudo
	p.ValorRecaudar = &v
	p.ReferenciaRecaudo = &r
	return submitMCP(ctx, localCfg, api.BuildGuia(p, localCfg), in.DryRun)
}

func handleCreate(ctx context.Context, _ *mcp.CallToolRequest, in mcpCreateInput) (*mcp.CallToolResult, any, error) {
	if len(in.Body) == 0 {
		return mcpErr(api.NewValidationError(api.ErrCodeMissingField, "body is required (full create-guide request)"))
	}
	api.ApplyDefaults(in.Body, cfg)
	return submitMCP(ctx, cfg, in.Body, in.DryRun)
}

func handleConsultar(ctx context.Context, _ *mcp.CallToolRequest, in mcpNumeroInput) (*mcp.CallToolResult, any, error) {
	if err := api.ValidateID(in.NumeroGuia, "numeroGuia"); err != nil {
		return mcpErr(err)
	}
	resp, err := api.New(cfg).ConsultarGuia(ctx, in.NumeroGuia)
	if err != nil {
		return mcpErr(err)
	}
	return mcpResult(guiaEnvelope(resp))
}

func handleAnular(ctx context.Context, _ *mcp.CallToolRequest, in mcpAnularInput) (*mcp.CallToolResult, any, error) {
	if err := api.ValidateID(in.NumeroGuia, "numeroGuia"); err != nil {
		return mcpErr(err)
	}
	if in.DryRun {
		return mcpResult(map[string]any{"ok": true, "dry_run": true, "action": "anular", "numeroGuia": in.NumeroGuia})
	}
	if !in.Confirm {
		return mcpErr(api.NewValidationError(api.ErrCodeInvalidInput, "refusing to cancel without confirm:true (destructive)"))
	}
	resp, err := api.New(cfg).AnularGuia(ctx, in.NumeroGuia)
	if err != nil {
		return mcpErr(err)
	}
	return mcpResult(guiaEnvelope(resp))
}

func handleAuthStatus(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	c := api.New(cfg)
	if err := c.EnsureAuth(ctx); err != nil {
		return mcpErr(err)
	}
	source := "client_credentials"
	if os.Getenv("COORD_TOKEN") != "" {
		source = "env:COORD_TOKEN"
	}
	return mcpResult(map[string]any{
		"ok":            true,
		"authenticated": c.Token() != "",
		"source":        source,
		"base_url":      cfg.APIBaseURL,
	})
}

// ─── shared helpers ──────────────────────────────────────────────────────────

// cfgWithOverrides returns a per-call copy of the global config with any
// identity overrides from the tool input applied (config is all value fields,
// so a shallow copy is a safe, isolated snapshot).
func cfgWithOverrides(in mcpGuiaInput) *config.Config {
	c := *cfg
	if in.CodigoPais != 0 {
		c.CodigoPais = in.CodigoPais
	}
	if in.Identificacion != "" {
		c.Identificacion = in.Identificacion
	}
	if in.IDProceso != 0 {
		c.IDProceso = in.IDProceso
	}
	return &c
}

func paramsFromMCP(in mcpGuiaInput) api.GuiaParams {
	tipoProducto := in.TipoProducto
	if tipoProducto == "" {
		tipoProducto = "4"
	}
	quienPaga := in.QuienPagaEnvio
	if quienPaga == "" {
		quienPaga = "1"
	}
	return api.GuiaParams{
		Contenido:      in.Contenido,
		Valoracion:     in.Valoracion,
		TipoProducto:   tipoProducto,
		QuienPagaEnvio: quienPaga,
		Observaciones:  in.Observaciones,
		ReferenciaGuia: in.ReferenciaGuia,
		Remitente:      in.Remitente,
		Destinatario:   in.Destinatario,
		Detalle:        in.Detalle,
	}
}

// submitMCP validates, optionally dry-runs, then creates the guide — the MCP
// analogue of the CLI's submitGuia, returning the same {ok, guia|dry_run}
// envelope as tool content.
func submitMCP(ctx context.Context, c *config.Config, body map[string]any, dryRun bool) (*mcp.CallToolResult, any, error) {
	if err := api.ValidateGuiaBody(body); err != nil {
		return mcpErr(err)
	}
	if dryRun {
		return mcpResult(map[string]any{"ok": true, "dry_run": true, "payload": body})
	}
	resp, err := api.New(c).CreateGuia(ctx, body)
	if err != nil {
		return mcpErr(err)
	}
	return mcpResult(guiaEnvelope(resp))
}

// guiaEnvelope wraps an upstream response in {ok:true, guia:...}, preserving the
// original JSON shape (object/array/scalar).
func guiaEnvelope(resp json.RawMessage) any {
	var v any
	if err := json.Unmarshal(resp, &v); err == nil {
		return map[string]any{"ok": true, "guia": v}
	}
	return map[string]any{"ok": true, "guia": string(resp)}
}

func mcpResult(v any) (*mcp.CallToolResult, any, error) {
	b, _ := json.MarshalIndent(v, "", "  ")
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
}

// mcpErr returns a tool-error result carrying the stable code (PRA8) so an
// agent can branch on it even through the MCP boundary.
func mcpErr(err error) (*mcp.CallToolResult, any, error) {
	code, msg := "unknown", err.Error()
	if ae, ok := err.(*api.APIError); ok {
		code, msg = ae.Code, ae.Message
	}
	b, _ := json.MarshalIndent(map[string]any{"ok": false, "code": code, "error": msg}, "", "  ")
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
}
