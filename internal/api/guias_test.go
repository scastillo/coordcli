package api

import (
	"encoding/json"
	"testing"

	"github.com/scastillo/coord-cli/internal/config"
)

func testConfig() *config.Config {
	return &config.Config{
		Identificacion:  "G100224TC1",
		IDProceso:       102543,
		DivisionCliente: "01",
		CodigoPais:      484,
		TipoCuenta:      1,
		Usuario:         "pruebas@mlg.com",
		Fuente:          "integracion",
	}
}

func sampleRemitente() map[string]any {
	return map[string]any{"nombreRemitente": "Prueba", "direccionRemitente": "Calle 2"}
}
func sampleDestinatario() map[string]any {
	return map[string]any{"nombreDestinatario": "Prueba", "direccionDestinatario": "Calle 12"}
}
func samplePaquete() map[string]any {
	return map[string]any{"pesoReal": "10", "largo": "22", "ancho": "11", "alto": "16", "unidades": 1, "ubl": 0, "valorDeclarado": 151}
}

func TestBuildGuia_Estandar_NullRecaudo(t *testing.T) {
	t.Parallel()
	p := GuiaParams{
		NivelServicio: NivelEstandar,
		Contenido:     "Paquete",
		Valoracion:    "151",
		TipoProducto:  "4",
		QuienPagaEnvio: "1",
		Remitente:     sampleRemitente(),
		Destinatario:  sampleDestinatario(),
		Detalle:       []map[string]any{samplePaquete()},
	}
	body := BuildGuia(p, testConfig())

	// Estándar must emit literal JSON null for recaudo — the classic typed-nil
	// trap would make these non-null. Round-trip through JSON to be sure.
	raw, _ := json.Marshal(body)
	var m map[string]json.RawMessage
	json.Unmarshal(raw, &m)
	if string(m["valorRecaudar"]) != "null" {
		t.Errorf("valorRecaudar = %s, want null", m["valorRecaudar"])
	}
	if string(m["referenciaRecaudo"]) != "null" {
		t.Errorf("referenciaRecaudo = %s, want null", m["referenciaRecaudo"])
	}
	if body["nivelServicio"] != NivelEstandar {
		t.Errorf("nivelServicio = %v, want %d", body["nivelServicio"], NivelEstandar)
	}
	if body["tipoGuia"] != 1 {
		t.Errorf("tipoGuia = %v, want 1", body["tipoGuia"])
	}
	if body["identificacion"] != "G100224TC1" {
		t.Errorf("identificacion not taken from config: %v", body["identificacion"])
	}
	// A clean Estándar body must validate.
	if err := ValidateGuiaBody(body); err != nil {
		t.Errorf("clean Estándar body failed validation: %v", err)
	}
}

func TestBuildGuia_RCE_SetsRecaudo(t *testing.T) {
	t.Parallel()
	v := int64(150000)
	r := "ORDEN-998877"
	p := GuiaParams{
		NivelServicio:     NivelRCE,
		Contenido:         "Tenis de cuero",
		Valoracion:        "200000",
		ValorRecaudar:     &v,
		ReferenciaRecaudo: &r,
		Remitente:         sampleRemitente(),
		Destinatario:      sampleDestinatario(),
		Detalle:           []map[string]any{samplePaquete()},
	}
	body := BuildGuia(p, testConfig())
	if got, _ := asInt64(body["valorRecaudar"]); got != 150000 {
		t.Errorf("valorRecaudar = %v, want 150000", body["valorRecaudar"])
	}
	if body["referenciaRecaudo"] != "ORDEN-998877" {
		t.Errorf("referenciaRecaudo = %v", body["referenciaRecaudo"])
	}
	if err := ValidateGuiaBody(body); err != nil {
		t.Errorf("clean RCE body failed validation: %v", err)
	}
}

func TestValidateGuiaBody(t *testing.T) {
	t.Parallel()

	base := func() map[string]any {
		return map[string]any{
			"nivelServicio":     NivelEstandar,
			"detalle":           []any{map[string]any{"pesoReal": "1"}},
			"datosRemitente":    map[string]any{"nombreRemitente": "A"},
			"datosDestinatario": map[string]any{"nombreDestinatario": "B"},
			"valorRecaudar":     nil,
			"referenciaRecaudo": nil,
		}
	}

	tests := []struct {
		name   string
		mutate func(map[string]any)
		code   string // "" = valid
	}{
		{"clean estandar", func(m map[string]any) {}, ""},
		{"missing nivelServicio", func(m map[string]any) { delete(m, "nivelServicio") }, ErrCodeMissingField},
		{"empty detalle", func(m map[string]any) { m["detalle"] = []any{} }, ErrCodeMissingField},
		{"missing detalle", func(m map[string]any) { delete(m, "detalle") }, ErrCodeMissingField},
		{"missing remitente", func(m map[string]any) { delete(m, "datosRemitente") }, ErrCodeMissingField},
		{"empty remitente", func(m map[string]any) { m["datosRemitente"] = map[string]any{} }, ErrCodeMissingField},
		{"missing destinatario", func(m map[string]any) { delete(m, "datosDestinatario") }, ErrCodeMissingField},
		{"estandar with valorRecaudar", func(m map[string]any) { m["valorRecaudar"] = float64(500) }, ErrCodeRecaudoNotAllowed},
		{"estandar with referenciaRecaudo", func(m map[string]any) { m["referenciaRecaudo"] = "X" }, ErrCodeRecaudoNotAllowed},
		{"rce ok", func(m map[string]any) {
			m["nivelServicio"] = NivelRCE
			m["valorRecaudar"] = float64(150000)
			m["referenciaRecaudo"] = "ORDEN-1"
		}, ""},
		{"rce missing valorRecaudar", func(m map[string]any) {
			m["nivelServicio"] = NivelRCE
			m["referenciaRecaudo"] = "ORDEN-1"
		}, ErrCodeRecaudoRequired},
		{"rce zero valorRecaudar", func(m map[string]any) {
			m["nivelServicio"] = NivelRCE
			m["valorRecaudar"] = float64(0)
			m["referenciaRecaudo"] = "ORDEN-1"
		}, ErrCodeRecaudoRequired},
		{"control char in string (sanitizer)", func(m map[string]any) {
			m["datosRemitente"] = map[string]any{"nombreRemitente": "bad\x01name"}
		}, ErrCodeInvalidControl},
		{"control char nested in detalle", func(m map[string]any) {
			m["detalle"] = []any{map[string]any{"referencia": "x\x07y"}}
		}, ErrCodeInvalidControl},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := base()
			tt.mutate(m)
			err := ValidateGuiaBody(m)
			gotCode := ""
			if err != nil {
				gotCode = err.(*APIError).Code
			}
			if gotCode != tt.code {
				t.Errorf("ValidateGuiaBody code = %q, want %q (err=%v)", gotCode, tt.code, err)
			}
		})
	}
}

func TestApplyDefaults(t *testing.T) {
	t.Parallel()
	cfg := testConfig()

	t.Run("fills missing identity", func(t *testing.T) {
		t.Parallel()
		body := map[string]any{"nivelServicio": 1}
		ApplyDefaults(body, cfg)
		if body["identificacion"] != "G100224TC1" {
			t.Errorf("identificacion = %v", body["identificacion"])
		}
		if body["codigoPais"] != 484 {
			t.Errorf("codigoPais = %v", body["codigoPais"])
		}
		if body["tipoGuia"] != 1 {
			t.Errorf("tipoGuia = %v", body["tipoGuia"])
		}
	})

	t.Run("does not overwrite caller values", func(t *testing.T) {
		t.Parallel()
		body := map[string]any{"identificacion": "OVERRIDE", "codigoPais": 170}
		ApplyDefaults(body, cfg)
		if body["identificacion"] != "OVERRIDE" {
			t.Errorf("identificacion was overwritten: %v", body["identificacion"])
		}
		if body["codigoPais"] != 170 {
			t.Errorf("codigoPais was overwritten: %v", body["codigoPais"])
		}
	})
}

func TestAsIntCoercions(t *testing.T) {
	t.Parallel()
	if n, err := asInt(float64(22)); err != nil || n != 22 {
		t.Errorf("asInt(float64) = %d, %v", n, err)
	}
	if n, err := asInt(22); err != nil || n != 22 {
		t.Errorf("asInt(int) = %d, %v", n, err)
	}
	if _, err := asInt("nope"); err == nil {
		t.Error("asInt(string) should error")
	}
	if n, err := asInt64(float64(150000)); err != nil || n != 150000 {
		t.Errorf("asInt64(float64) = %d, %v", n, err)
	}
}
