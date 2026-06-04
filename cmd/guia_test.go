package cmd

import (
	"testing"

	"github.com/scastillo/coord-cli/internal/api"
)

func codeOf(err error) string {
	if err == nil {
		return ""
	}
	if ae, ok := err.(*api.APIError); ok {
		return ae.Code
	}
	return "non_api_error"
}

func TestParseJSONObject(t *testing.T) {
	t.Parallel()
	if _, err := parseJSONObject("", "remitente"); codeOf(err) != api.ErrCodeMissingField {
		t.Errorf("empty: code = %q", codeOf(err))
	}
	if _, err := parseJSONObject("not json", "remitente"); codeOf(err) != api.ErrCodeInvalidInput {
		t.Errorf("bad json: code = %q", codeOf(err))
	}
	m, err := parseJSONObject(`{"nombreRemitente":"A"}`, "remitente")
	if err != nil || m["nombreRemitente"] != "A" {
		t.Errorf("valid: m=%v err=%v", m, err)
	}
}

func TestParseJSONArray(t *testing.T) {
	t.Parallel()
	if _, err := parseJSONArray("", "detalle"); codeOf(err) != api.ErrCodeMissingField {
		t.Errorf("empty string: code = %q", codeOf(err))
	}
	if _, err := parseJSONArray("[]", "detalle"); codeOf(err) != api.ErrCodeMissingField {
		t.Errorf("empty array: code = %q", codeOf(err))
	}
	if _, err := parseJSONArray("{}", "detalle"); codeOf(err) != api.ErrCodeInvalidInput {
		t.Errorf("object not array: code = %q", codeOf(err))
	}
	arr, err := parseJSONArray(`[{"pesoReal":"2"}]`, "detalle")
	if err != nil || len(arr) != 1 {
		t.Errorf("valid: arr=%v err=%v", arr, err)
	}
}

func TestBuildParamsFromFlags(t *testing.T) {
	t.Parallel()
	good := func() *guiaFlags {
		return &guiaFlags{
			remitente:    `{"nombreRemitente":"A"}`,
			destinatario: `{"nombreDestinatario":"B"}`,
			detalle:      `[{"pesoReal":"2"}]`,
			contenido:    "Paquete",
			valoracion:   "151",
			quienPaga:    "1",
			tipoProducto: "4",
		}
	}

	t.Run("happy path", func(t *testing.T) {
		t.Parallel()
		p, err := buildParamsFromFlags(good())
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		if p.Contenido != "Paquete" || p.Valoracion != "151" {
			t.Errorf("params = %+v", p)
		}
		if p.Remitente["nombreRemitente"] != "A" || len(p.Detalle) != 1 {
			t.Errorf("nested blocks not parsed: %+v", p)
		}
	})

	tests := []struct {
		name   string
		mutate func(*guiaFlags)
		code   string
	}{
		{"missing remitente", func(f *guiaFlags) { f.remitente = "" }, api.ErrCodeMissingField},
		{"bad destinatario json", func(f *guiaFlags) { f.destinatario = "{" }, api.ErrCodeInvalidInput},
		{"empty detalle", func(f *guiaFlags) { f.detalle = "[]" }, api.ErrCodeMissingField},
		{"missing contenido", func(f *guiaFlags) { f.contenido = "" }, api.ErrCodeMissingField},
		{"missing valoracion", func(f *guiaFlags) { f.valoracion = "" }, api.ErrCodeMissingField},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := good()
			tt.mutate(f)
			_, err := buildParamsFromFlags(f)
			if codeOf(err) != tt.code {
				t.Errorf("code = %q, want %q", codeOf(err), tt.code)
			}
		})
	}
}
