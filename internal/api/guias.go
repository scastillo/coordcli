package api

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/scastillo/coord-cli/internal/config"
)

// Service levels (nivelServicio) documented in the integration PDF.
const (
	NivelEstandar = 1  // Guía Estándar
	NivelRCE      = 22 // Guía RCE — Recaudo Contra Entrega (cash on delivery)
)

// Paquete is one entry of the `detalle` array — a physical package.
// Dimensions and weight are strings on the wire (as in the PDF examples).
type Paquete struct {
	PesoReal       string `json:"pesoReal"`       // weight in kg
	Largo          string `json:"largo"`          // length in cm
	Ancho          string `json:"ancho"`          // width in cm
	Alto           string `json:"alto"`           // height in cm
	Unidades       int    `json:"unidades"`       // number of identical packages
	UBL            int    `json:"ubl"`            // Unidad Básica de Logística — always 0
	Referencia     string `json:"referencia"`     // per-package reference
	ValorDeclarado int64  `json:"valorDeclarado"` // insured value for this package
}

// GuiaParams carries the per-request inputs supplied via convenience flags.
// Identity fields (identificacion, idProceso, …) are NOT here — they default
// from config and are merged in by BuildGuia.
type GuiaParams struct {
	NivelServicio     int
	Contenido         string
	Valoracion        string
	ValorRecaudar     *int64  // required for RCE, must be nil for Estándar
	ReferenciaRecaudo *string // required for RCE, must be nil for Estándar
	TipoProducto      string
	QuienPagaEnvio    string
	TipoEnvioEspecial bool
	ReferenciaGuia    string
	Observaciones     string
	Remitente         map[string]any
	Destinatario      map[string]any
	Detalle           []map[string]any
}

// BuildGuia assembles a complete create-guide body as a generic map, merging
// the per-request params with the identity defaults from config. Returning a
// map (not a typed struct) keeps the convenience path and the raw --json path
// on a single representation and preserves any extra keys a caller supplied in
// the nested blocks (PRA1 — zero-translation passthrough).
func BuildGuia(p GuiaParams, cfg *config.Config) map[string]any {
	detalle := make([]any, 0, len(p.Detalle))
	for _, d := range p.Detalle {
		detalle = append(detalle, d)
	}

	// Convert the recaudo pointers to untyped values so a nil pointer becomes
	// an untyped nil in the map (JSON null, and `== nil` true for validation).
	// Storing a typed nil *int64 in an `any` would make `v == nil` false — the
	// classic Go nil-interface trap — and wrongly trip the RCE invariant.
	var valorRecaudar, referenciaRecaudo any
	if p.ValorRecaudar != nil {
		valorRecaudar = *p.ValorRecaudar
	}
	if p.ReferenciaRecaudo != nil {
		referenciaRecaudo = *p.ReferenciaRecaudo
	}

	body := map[string]any{
		"identificacion":    cfg.Identificacion,
		"idProceso":         cfg.IDProceso,
		"divisionCliente":   cfg.DivisionCliente,
		"codigoPais":        cfg.CodigoPais,
		"valoracion":        p.Valoracion,
		"tipoCuenta":        cfg.TipoCuenta,
		"contenido":         p.Contenido,
		"nivelServicio":     p.NivelServicio,
		"valorRecaudar":     valorRecaudar,     // untyped nil → JSON null for Estándar
		"referenciaRecaudo": referenciaRecaudo, // untyped nil → JSON null for Estándar
		"detalle":           detalle,
		"datosRemitente":    p.Remitente,
		"datosDestinatario": p.Destinatario,
		"tipoGuia":          1, // PDF: always 1
		"referenciaGuia":    p.ReferenciaGuia,
		"usuario":           cfg.Usuario,
		"fuente":            cfg.Fuente,
		"observaciones":     p.Observaciones,
		"tipoProducto":      p.TipoProducto,
		"quienPagaEnvio":    p.QuienPagaEnvio,
		"tipoEnvioEspecial": p.TipoEnvioEspecial,
	}
	return body
}

// ApplyDefaults fills missing top-level identity fields on a raw --json body
// from config, so an agent can supply only the shipment-specific fields and
// let the CLI inject the contract identity. Existing keys are never
// overwritten.
func ApplyDefaults(body map[string]any, cfg *config.Config) {
	setIfAbsent := func(key string, val any) {
		if _, ok := body[key]; !ok {
			body[key] = val
		}
	}
	if cfg.Identificacion != "" {
		setIfAbsent("identificacion", cfg.Identificacion)
	}
	if cfg.IDProceso != 0 {
		setIfAbsent("idProceso", cfg.IDProceso)
	}
	setIfAbsent("divisionCliente", cfg.DivisionCliente)
	setIfAbsent("codigoPais", cfg.CodigoPais)
	setIfAbsent("tipoCuenta", cfg.TipoCuenta)
	if cfg.Usuario != "" {
		setIfAbsent("usuario", cfg.Usuario)
	}
	setIfAbsent("fuente", cfg.Fuente)
	setIfAbsent("tipoGuia", 1)
}

// ValidateGuiaBody enforces the invariants an agent cannot infer (P7/PRA13)
// and sanitizes every string against control characters (PRA4). It operates on
// the generic body map so it guards both the convenience and raw-JSON paths.
func ValidateGuiaBody(body map[string]any) error {
	// Sanitize all string values recursively before anything else.
	if err := sanitizeValue(body, "body"); err != nil {
		return err
	}

	nivel, err := asInt(body["nivelServicio"])
	if err != nil {
		return NewValidationError(ErrCodeMissingField, "nivelServicio is required and must be an integer (1 = Estándar, 22 = RCE)")
	}

	// detalle must be a non-empty array — a guide with no packages is invalid.
	det, ok := body["detalle"].([]any)
	if !ok || len(det) == 0 {
		return NewValidationError(ErrCodeMissingField, "detalle must be a non-empty array of packages")
	}

	if !hasNonEmptyMap(body["datosRemitente"]) {
		return NewValidationError(ErrCodeMissingField, "datosRemitente is required")
	}
	if !hasNonEmptyMap(body["datosDestinatario"]) {
		return NewValidationError(ErrCodeMissingField, "datosDestinatario is required")
	}

	recaudoSet := !isNilOrAbsent(body["valorRecaudar"]) || !isNilOrAbsent(body["referenciaRecaudo"])

	if nivel == NivelRCE {
		// RCE requires both recaudo fields.
		if isNilOrAbsent(body["valorRecaudar"]) || isNilOrAbsent(body["referenciaRecaudo"]) {
			return NewValidationError(ErrCodeRecaudoRequired,
				"RCE guide (nivelServicio 22) requires valorRecaudar and referenciaRecaudo")
		}
		if v, err := asInt64(body["valorRecaudar"]); err != nil || v <= 0 {
			return NewValidationError(ErrCodeRecaudoRequired, "valorRecaudar must be a positive amount for an RCE guide")
		}
	} else if recaudoSet {
		// Non-RCE guide must not carry collection fields.
		return NewValidationError(ErrCodeRecaudoNotAllowed,
			fmt.Sprintf("valorRecaudar/referenciaRecaudo are only valid for RCE (nivelServicio 22), not nivelServicio %d", nivel))
	}

	return nil
}

// CreateGuia POSTs the assembled body to the create-guide endpoint and returns
// the raw response. Side effect: creates a shipping guide in the Coordinadora
// system (billable). The caller is responsible for --dry-run gating.
func (c *Client) CreateGuia(ctx context.Context, body any) (json.RawMessage, error) {
	return c.Post(ctx, c.cfg.GuiaPath, body)
}

// ConsultarGuia fetches the current status/detail of a guide by its number
// (read-only). The number is validated for path-safety by the caller (PRA4).
func (c *Client) ConsultarGuia(ctx context.Context, numeroGuia string) (json.RawMessage, error) {
	return c.Get(ctx, c.cfg.ConsultaPath+"/"+numeroGuia)
}

// AnularGuia cancels a guide by its number. Side effect: voids the guide in the
// Coordinadora system. The caller is responsible for --dry-run/confirmation
// gating and for validating the number for path-safety (PRA4).
func (c *Client) AnularGuia(ctx context.Context, numeroGuia string) (json.RawMessage, error) {
	return c.Post(ctx, c.cfg.GuiaPath+"/"+numeroGuia+"/anular", map[string]any{})
}

// ─── helpers ─────────────────────────────────────────────────────────────────

// sanitizeValue walks a decoded JSON value rejecting control characters in any
// string (PRA4). Returns a coded error identifying the offending path.
func sanitizeValue(v any, path string) error {
	switch t := v.(type) {
	case string:
		if hasControl(t) {
			return NewValidationError(ErrCodeInvalidControl, fmt.Sprintf("control characters in %s", path))
		}
	case map[string]any:
		for k, val := range t {
			if err := sanitizeValue(val, path+"."+k); err != nil {
				return err
			}
		}
	case []any:
		for i, val := range t {
			if err := sanitizeValue(val, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func hasNonEmptyMap(v any) bool {
	m, ok := v.(map[string]any)
	return ok && len(m) > 0
}

// isNilOrAbsent reports whether a field is missing or explicitly null.
func isNilOrAbsent(v any) bool { return v == nil }

// asInt coerces JSON numbers (float64), ints, and numeric strings to int.
func asInt(v any) (int, error) {
	switch t := v.(type) {
	case int:
		return t, nil
	case int64:
		return int(t), nil
	case float64:
		return int(t), nil
	case json.Number:
		n, err := t.Int64()
		return int(n), err
	}
	return 0, fmt.Errorf("not an integer: %v", v)
}

func asInt64(v any) (int64, error) {
	switch t := v.(type) {
	case int:
		return int64(t), nil
	case int64:
		return t, nil
	case *int64:
		if t == nil {
			return 0, fmt.Errorf("nil")
		}
		return *t, nil
	case float64:
		return int64(t), nil
	case json.Number:
		return t.Int64()
	}
	return 0, fmt.Errorf("not an integer: %v", v)
}
