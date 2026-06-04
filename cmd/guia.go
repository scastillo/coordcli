package cmd

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/scastillo/coord-cli/internal/api"
	"github.com/scastillo/coord-cli/internal/output"
	"github.com/spf13/cobra"
)

// guiaFlags holds the inputs shared by `guia estandar` and `guia rce`.
type guiaFlags struct {
	remitente    string
	destinatario string
	detalle      string
	contenido    string
	valoracion   string

	tipoProducto   string
	quienPaga      string
	envioEspecial  bool
	referenciaGuia string
	observaciones  string

	// RCE only
	valorRecaudar     int64
	referenciaRecaudo string

	// identity overrides (default from config/env)
	identificacion  string
	idProceso       int
	divisionCliente string
	codigoPais      int
	tipoCuenta      int
	usuario         string
	fuente          string

	dryRun bool
	fields string
}

func newGuiaCmd() *cobra.Command {
	guia := &cobra.Command{
		Use:   "guia",
		Short: "Create Coordinadora shipping guides",
		Long: "Create a Guía Estándar (nivelServicio 1) or Guía RCE / Recaudo Contra Entrega\n" +
			"(nivelServicio 22). Use 'estandar'/'rce' for the convenience flag path, or\n" +
			"'create --json' to pass a full request body verbatim.",
	}
	guia.AddCommand(newGuiaEstandarCmd(), newGuiaRCECmd(), newGuiaCreateCmd(),
		newGuiaConsultarCmd(), newGuiaAnularCmd())
	return guia
}

// addCommonGuiaFlags registers the flags shared by estandar and rce.
func addCommonGuiaFlags(cmd *cobra.Command, f *guiaFlags) {
	cmd.Flags().StringVar(&f.remitente, "remitente", "", "Sender block as JSON (datosRemitente). Required.")
	cmd.Flags().StringVar(&f.destinatario, "destinatario", "", "Recipient block as JSON (datosDestinatario). Required.")
	cmd.Flags().StringVar(&f.detalle, "detalle", "", "Packages as a JSON array (detalle). Required.")
	cmd.Flags().StringVar(&f.contenido, "contenido", "", "Physical description of the goods. Required.")
	cmd.Flags().StringVar(&f.valoracion, "valoracion", "", "Total declared value in local currency. Required.")

	cmd.Flags().StringVar(&f.tipoProducto, "tipo-producto", "4", "Internal cargo category (0 or 4)")
	cmd.Flags().StringVar(&f.quienPaga, "quien-paga", "1", "Freight payer: 1=Remitente, 2=Destinatario")
	cmd.Flags().BoolVar(&f.envioEspecial, "envio-especial", false, "tipoEnvioEspecial — non-standard logistics handling")
	cmd.Flags().StringVar(&f.referenciaGuia, "referencia-guia", "", "Client-internal guide reference")
	cmd.Flags().StringVar(&f.observaciones, "observaciones", "", "Additional shipment notes")

	// Identity overrides — default from config/env when left empty/zero.
	cmd.Flags().StringVar(&f.identificacion, "identificacion", "", "Contract holder RFC/NIT (default COORD_IDENTIFICACION)")
	cmd.Flags().IntVar(&f.idProceso, "id-proceso", 0, "Logistics process id (default COORD_ID_PROCESO)")
	cmd.Flags().StringVar(&f.divisionCliente, "division-cliente", "", "Division/branch code (default COORD_DIVISION_CLIENTE)")
	cmd.Flags().IntVar(&f.codigoPais, "codigo-pais", 0, "ISO-3166 numeric country: 484=Mexico, 170=Colombia (default COORD_CODIGO_PAIS)")
	cmd.Flags().IntVar(&f.tipoCuenta, "tipo-cuenta", 0, "Billing modality (default COORD_TIPO_CUENTA)")
	cmd.Flags().StringVar(&f.usuario, "usuario", "", "Requesting user email (default COORD_USUARIO)")
	cmd.Flags().StringVar(&f.fuente, "fuente", "", "Origin system identifier (default COORD_FUENTE)")

	cmd.Flags().BoolVar(&f.dryRun, "dry-run", false, "Validate and resolve the payload without creating the guide")
	cmd.Flags().StringVar(&f.fields, "fields", "", "Comma-separated response field mask (e.g. numeroGuia,url)")
}

// applyIdentityOverrides mutates the per-invocation config from any identity
// flags the caller set, so flags take precedence over env defaults. Uses
// cobra's Changed() rather than zero-value checks so an explicitly-passed value
// always wins — a 0/"" default can't be confused with "not provided".
func applyIdentityOverrides(cmd *cobra.Command, f *guiaFlags) {
	fl := cmd.Flags()
	if fl.Changed("identificacion") {
		cfg.Identificacion = f.identificacion
	}
	if fl.Changed("id-proceso") {
		cfg.IDProceso = f.idProceso
	}
	if fl.Changed("division-cliente") {
		cfg.DivisionCliente = f.divisionCliente
	}
	if fl.Changed("codigo-pais") {
		cfg.CodigoPais = f.codigoPais
	}
	if fl.Changed("tipo-cuenta") {
		cfg.TipoCuenta = f.tipoCuenta
	}
	if fl.Changed("usuario") {
		cfg.Usuario = f.usuario
	}
	if fl.Changed("fuente") {
		cfg.Fuente = f.fuente
	}
}

// parseJSONObject parses a JSON object flag into a map, with a coded error.
func parseJSONObject(s, label string) (map[string]any, error) {
	if s == "" {
		return nil, api.NewValidationError(api.ErrCodeMissingField, fmt.Sprintf("--%s is required (JSON object)", label))
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, api.NewValidationError(api.ErrCodeInvalidInput, fmt.Sprintf("--%s is not a valid JSON object: %v", label, err))
	}
	return m, nil
}

// parseJSONArray parses a JSON array of objects flag into a slice of maps.
func parseJSONArray(s, label string) ([]map[string]any, error) {
	if s == "" {
		return nil, api.NewValidationError(api.ErrCodeMissingField, fmt.Sprintf("--%s is required (JSON array)", label))
	}
	var arr []map[string]any
	if err := json.Unmarshal([]byte(s), &arr); err != nil {
		return nil, api.NewValidationError(api.ErrCodeInvalidInput, fmt.Sprintf("--%s is not a valid JSON array of objects: %v", label, err))
	}
	if len(arr) == 0 {
		return nil, api.NewValidationError(api.ErrCodeMissingField, fmt.Sprintf("--%s must contain at least one package", label))
	}
	return arr, nil
}

// buildParamsFromFlags assembles GuiaParams common to estandar and rce.
func buildParamsFromFlags(f *guiaFlags) (api.GuiaParams, error) {
	rem, err := parseJSONObject(f.remitente, "remitente")
	if err != nil {
		return api.GuiaParams{}, err
	}
	dest, err := parseJSONObject(f.destinatario, "destinatario")
	if err != nil {
		return api.GuiaParams{}, err
	}
	det, err := parseJSONArray(f.detalle, "detalle")
	if err != nil {
		return api.GuiaParams{}, err
	}
	if f.contenido == "" {
		return api.GuiaParams{}, api.NewValidationError(api.ErrCodeMissingField, "--contenido is required")
	}
	if f.valoracion == "" {
		return api.GuiaParams{}, api.NewValidationError(api.ErrCodeMissingField, "--valoracion is required")
	}
	return api.GuiaParams{
		Contenido:         f.contenido,
		Valoracion:        f.valoracion,
		TipoProducto:      f.tipoProducto,
		QuienPagaEnvio:    f.quienPaga,
		TipoEnvioEspecial: f.envioEspecial,
		ReferenciaGuia:    f.referenciaGuia,
		Observaciones:     f.observaciones,
		Remitente:         rem,
		Destinatario:      dest,
		Detalle:           det,
	}, nil
}

func newGuiaEstandarCmd() *cobra.Command {
	f := &guiaFlags{}
	cmd := &cobra.Command{
		Use:   "estandar",
		Short: "Create a Guía Estándar (nivelServicio 1)",
		Long: "Create a standard shipping guide. valorRecaudar/referenciaRecaudo are sent as\n" +
			"null — use 'guia rce' for cash-on-delivery shipments.\n\n" +
			"Example:\n" +
			"  coord guia estandar \\\n" +
			"    --contenido 'Paquete' --valoracion 151 \\\n" +
			"    --detalle '[{\"pesoReal\":\"10\",\"largo\":\"22\",\"ancho\":\"11\",\"alto\":\"16\",\"unidades\":1,\"ubl\":0,\"referencia\":\"\",\"valorDeclarado\":151}]' \\\n" +
			"    --remitente '{\"nombreRemitente\":\"Prueba\",\"direccionRemitente\":\"Calle 2\",\"codigoPostalRemitente\":\"01020\",\"indicativoRemitente\":\"52\",\"celularRemitente\":\"5512345678\",\"correoRemitente\":\"prueba@mlg.com\",\"localidadRemitente\":\"Colonia\"}' \\\n" +
			"    --destinatario '{\"nombreDestinatario\":\"Prueba\",\"direccionDestinatario\":\"Calle 12\",\"codigoPostalDestinatario\":\"01020\",\"indicativoDestinatario\":\"52\",\"celularDestinatario\":\"5512345678\",\"correoDestinatario\":\"prueba@mlg.com\"}' \\\n" +
			"    --dry-run",
		RunE: wrapRunE(func(cmd *cobra.Command, args []string) error {
			applyIdentityOverrides(cmd, f)
			params, err := buildParamsFromFlags(f)
			if err != nil {
				return err
			}
			params.NivelServicio = api.NivelEstandar
			params.ValorRecaudar = nil
			params.ReferenciaRecaudo = nil
			body := api.BuildGuia(params, cfg)
			return submitGuia(ctxOf(cmd), body, f.dryRun, f.fields, "estandar")
		}),
	}
	addCommonGuiaFlags(cmd, f)
	return cmd
}

func newGuiaRCECmd() *cobra.Command {
	f := &guiaFlags{}
	cmd := &cobra.Command{
		Use:   "rce",
		Short: "Create a Guía RCE — Recaudo Contra Entrega / cash on delivery (nivelServicio 22)",
		Long: "Create a cash-on-delivery guide. Requires --valor-recaudar (amount to collect at\n" +
			"delivery) and --referencia-recaudo.\n\n" +
			"Example:\n" +
			"  coord guia rce \\\n" +
			"    --contenido 'Tenis de cuero' --valoracion 200000 \\\n" +
			"    --valor-recaudar 150000 --referencia-recaudo ORDEN-998877 \\\n" +
			"    --detalle '[{\"pesoReal\":\"2\",\"largo\":\"30\",\"ancho\":\"20\",\"alto\":\"15\",\"unidades\":1,\"ubl\":0,\"referencia\":\"REF-001\",\"valorDeclarado\":200000}]' \\\n" +
			"    --remitente '{...}' --destinatario '{...}' --dry-run",
		RunE: wrapRunE(func(cmd *cobra.Command, args []string) error {
			applyIdentityOverrides(cmd, f)
			if f.valorRecaudar <= 0 {
				return api.NewValidationError(api.ErrCodeRecaudoRequired, "--valor-recaudar must be a positive amount for an RCE guide")
			}
			if f.referenciaRecaudo == "" {
				return api.NewValidationError(api.ErrCodeRecaudoRequired, "--referencia-recaudo is required for an RCE guide")
			}
			params, err := buildParamsFromFlags(f)
			if err != nil {
				return err
			}
			params.NivelServicio = api.NivelRCE
			v := f.valorRecaudar
			r := f.referenciaRecaudo
			params.ValorRecaudar = &v
			params.ReferenciaRecaudo = &r
			body := api.BuildGuia(params, cfg)
			return submitGuia(ctxOf(cmd), body, f.dryRun, f.fields, "rce")
		}),
	}
	addCommonGuiaFlags(cmd, f)
	cmd.Flags().Int64Var(&f.valorRecaudar, "valor-recaudar", 0, "Amount to collect from the recipient on delivery. Required.")
	cmd.Flags().StringVar(&f.referenciaRecaudo, "referencia-recaudo", "", "Collection reference. Required.")
	return cmd
}

func newGuiaCreateCmd() *cobra.Command {
	var jsonIn string
	var dryRun bool
	var fields string
	cmd := &cobra.Command{
		Use:   "create --json '<body>'",
		Short: "Create a guide from a raw JSON request body (zero-translation agent path)",
		Long: "Pass the full create-guide body verbatim. Missing top-level identity fields\n" +
			"(identificacion, idProceso, divisionCliente, codigoPais, tipoCuenta, usuario,\n" +
			"fuente, tipoGuia) are filled from config/env; everything else is forwarded as-is.\n" +
			"The same invariants are enforced as the convenience commands: nivelServicio 22\n" +
			"requires valorRecaudar + referenciaRecaudo; other levels must not carry them.",
		RunE: wrapRunE(func(cmd *cobra.Command, args []string) error {
			if jsonIn == "" {
				return api.NewValidationError(api.ErrCodeMissingField, "--json '<request body>' is required")
			}
			var body map[string]any
			if err := json.Unmarshal([]byte(jsonIn), &body); err != nil {
				return api.NewValidationError(api.ErrCodeInvalidInput, fmt.Sprintf("--json is not a valid JSON object: %v", err))
			}
			api.ApplyDefaults(body, cfg)
			return submitGuia(ctxOf(cmd), body, dryRun, fields, "raw_json")
		}),
	}
	cmd.Flags().StringVar(&jsonIn, "json", "", "Full create-guide request body as JSON. Required.")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Validate and resolve the payload without creating the guide")
	cmd.Flags().StringVar(&fields, "fields", "", "Comma-separated response field mask")
	return cmd
}

func newGuiaConsultarCmd() *cobra.Command {
	var fields string
	cmd := &cobra.Command{
		Use:   "consultar <numeroGuia>",
		Short: "Track/consult a guide by its number (read-only)",
		Args:  cobra.ExactArgs(1),
		RunE: wrapRunE(func(cmd *cobra.Command, args []string) error {
			numero := args[0]
			if err := api.ValidateID(numero, "numeroGuia"); err != nil {
				return err
			}
			resp, err := client.ConsultarGuia(ctxOf(cmd), numero)
			if err != nil {
				return err
			}
			return emitGuiaResponse(resp, fields)
		}),
	}
	cmd.Flags().StringVar(&fields, "fields", "", "Comma-separated response field mask")
	return cmd
}

func newGuiaAnularCmd() *cobra.Command {
	var dryRun, yes bool
	cmd := &cobra.Command{
		Use:   "anular <numeroGuia>",
		Short: "Cancel (anular) a guide by its number",
		Long: "Voids a guide in the Coordinadora system. Destructive — pass --dry-run to\n" +
			"preview, or -y/--yes to skip the confirmation prompt (required in JSON mode).",
		Args: cobra.ExactArgs(1),
		RunE: wrapRunE(func(cmd *cobra.Command, args []string) error {
			numero := args[0]
			if err := api.ValidateID(numero, "numeroGuia"); err != nil {
				return err
			}
			if dryRun {
				output.PrintJSON(map[string]any{"ok": true, "dry_run": true, "action": "anular", "numeroGuia": numero})
				return nil
			}
			if !yes {
				if output.IsJSON() {
					// Never block a non-interactive caller on a prompt (P1) —
					// require explicit --yes instead of deadlocking on stdin.
					return api.NewValidationError(api.ErrCodeInvalidInput,
						"refusing to cancel without confirmation — pass --yes (-y) to proceed")
				}
				fmt.Printf("Cancel guide %s? This cannot be undone. [y/N]: ", numero)
				var ans string
				fmt.Scanln(&ans)
				if ans != "y" && ans != "Y" {
					output.Println("Aborted.")
					return nil
				}
			}
			resp, err := client.AnularGuia(ctxOf(cmd), numero)
			if err != nil {
				return err
			}
			return emitGuiaResponse(resp, "")
		}),
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview the cancellation without performing it")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

// submitGuia validates, optionally dry-runs, then creates the guide and emits
// the response. Shared by all three guia create subcommands.
func submitGuia(ctx context.Context, body map[string]any, dryRun bool, fields, mode string) error {
	if err := api.ValidateGuiaBody(body); err != nil {
		return err
	}

	if dryRun {
		if output.IsJSON() {
			output.PrintJSON(map[string]any{"ok": true, "dry_run": true, "mode": mode, "payload": body})
		} else {
			pretty, _ := json.MarshalIndent(body, "", "  ")
			fmt.Printf("DRY RUN (%s) — would POST %s%s:\n%s\n", mode, cfg.APIBaseURL, cfg.GuiaPath, pretty)
		}
		return nil
	}

	resp, err := client.CreateGuia(ctx, body)
	if err != nil {
		return err
	}
	return emitGuiaResponse(resp, fields)
}

// emitGuiaResponse renders the create-guide response. The exact upstream shape
// is treated generically: a JSON object is wrapped as {ok:true, guia:...} and a
// field mask is applied; anything else is passed through under "guia".
func emitGuiaResponse(resp json.RawMessage, fields string) error {
	var obj map[string]any
	if err := json.Unmarshal(resp, &obj); err == nil {
		if mask := output.ParseFieldMask(fields); mask != nil {
			obj = output.PickFields(obj, mask)
		}
		if output.IsJSON() {
			output.PrintJSON(map[string]any{"ok": true, "guia": obj})
		} else {
			pretty, _ := json.MarshalIndent(obj, "", "  ")
			output.Green("Guide created:")
			fmt.Println(string(pretty))
		}
		return nil
	}

	// Non-object response (array/scalar) — emit verbatim under "guia".
	var any2 any
	if err := json.Unmarshal(resp, &any2); err != nil {
		return api.NewValidationError(api.ErrCodeParseResponse, "could not parse create-guide response")
	}
	if output.IsJSON() {
		output.PrintJSON(map[string]any{"ok": true, "guia": any2})
	} else {
		pretty, _ := json.MarshalIndent(any2, "", "  ")
		output.Green("Response:")
		fmt.Println(string(pretty))
	}
	return nil
}
