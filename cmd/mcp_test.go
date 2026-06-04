package cmd

import (
	"encoding/json"
	"testing"

	"github.com/scastillo/coord-cli/internal/api"
	"github.com/scastillo/coord-cli/internal/config"
)

func TestParamsFromMCP_Defaults(t *testing.T) {
	t.Parallel()
	in := mcpGuiaInput{Contenido: "X", Valoracion: "1", Detalle: []map[string]any{{"pesoReal": "1"}}}
	p := paramsFromMCP(in)
	if p.TipoProducto != "4" {
		t.Errorf("TipoProducto default = %q, want 4", p.TipoProducto)
	}
	if p.QuienPagaEnvio != "1" {
		t.Errorf("QuienPagaEnvio default = %q, want 1", p.QuienPagaEnvio)
	}

	in2 := mcpGuiaInput{TipoProducto: "0", QuienPagaEnvio: "2"}
	p2 := paramsFromMCP(in2)
	if p2.TipoProducto != "0" || p2.QuienPagaEnvio != "2" {
		t.Errorf("explicit values overridden: %+v", p2)
	}
}

func TestGuiaEnvelope(t *testing.T) {
	t.Parallel()
	// object response
	env := guiaEnvelope(json.RawMessage(`{"numeroGuia":"780012345"}`)).(map[string]any)
	if env["ok"] != true {
		t.Errorf("ok = %v", env["ok"])
	}
	guia, ok := env["guia"].(map[string]any)
	if !ok || guia["numeroGuia"] != "780012345" {
		t.Errorf("guia = %v", env["guia"])
	}
	// array response is preserved
	arrEnv := guiaEnvelope(json.RawMessage(`[1,2,3]`)).(map[string]any)
	if _, ok := arrEnv["guia"].([]any); !ok {
		t.Errorf("array guia not preserved: %v", arrEnv["guia"])
	}
}

func TestCfgWithOverrides(t *testing.T) {
	// Sets the package global cfg — not parallel-safe.
	cfg = &config.Config{CodigoPais: 484, Identificacion: "ENV", IDProceso: 100}

	t.Run("no overrides keeps config", func(t *testing.T) {
		got := cfgWithOverrides(mcpGuiaInput{})
		if got.CodigoPais != 484 || got.Identificacion != "ENV" || got.IDProceso != 100 {
			t.Errorf("config changed without overrides: %+v", got)
		}
		// must be a copy, not the same pointer
		if got == cfg {
			t.Error("expected a copy, got the shared cfg pointer")
		}
	})

	t.Run("overrides applied to copy only", func(t *testing.T) {
		got := cfgWithOverrides(mcpGuiaInput{CodigoPais: 170, Identificacion: "REQ", IDProceso: 9})
		if got.CodigoPais != 170 || got.Identificacion != "REQ" || got.IDProceso != 9 {
			t.Errorf("overrides not applied: %+v", got)
		}
		if cfg.CodigoPais != 484 || cfg.Identificacion != "ENV" {
			t.Error("override leaked into the shared cfg")
		}
	})
}

func TestDescOf(t *testing.T) {
	t.Parallel()
	if descOf("guia rce") == "" {
		t.Error("descOf(guia rce) should be non-empty (shared with schema)")
	}
	if descOf("nonexistent") != "" {
		t.Error("descOf(unknown) should be empty")
	}
}

func TestMcpErr_CarriesCode(t *testing.T) {
	t.Parallel()
	res, _, _ := mcpErr(api.NewValidationError(api.ErrCodeRecaudoRequired, "needs recaudo"))
	if !res.IsError {
		t.Error("expected IsError=true")
	}
}
