package output

import (
	"reflect"
	"testing"
)

func TestParseFieldMask(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"numeroGuia", []string{"numeroGuia"}},
		{"numeroGuia,estado", []string{"numeroGuia", "estado"}},
		{" a , b ,, c ", []string{"a", "b", "c"}},
		{"guia.numeroGuia,guia.estado", []string{"guia.numeroGuia", "guia.estado"}},
	}
	for _, tt := range tests {
		got := ParseFieldMask(tt.in)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ParseFieldMask(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestPickFields(t *testing.T) {
	t.Parallel()
	obj := map[string]any{
		"numeroGuia": "780012345",
		"estado":     "EN_TRANSITO",
		"valor":      150000,
		"remitente": map[string]any{
			"nombre":    "ABC",
			"direccion": "Calle 10",
		},
		"detalle": []any{
			map[string]any{"pesoReal": "2", "referencia": "R1"},
			map[string]any{"pesoReal": "3", "referencia": "R2"},
		},
	}

	t.Run("empty mask is pass-through", func(t *testing.T) {
		t.Parallel()
		got := PickFields(obj, nil)
		if len(got) != len(obj) {
			t.Errorf("expected pass-through, got %d keys", len(got))
		}
	})

	t.Run("top-level leaves", func(t *testing.T) {
		t.Parallel()
		got := PickFields(obj, []string{"numeroGuia", "estado"})
		if len(got) != 2 || got["numeroGuia"] != "780012345" || got["estado"] != "EN_TRANSITO" {
			t.Errorf("got %v", got)
		}
	})

	t.Run("nested path", func(t *testing.T) {
		t.Parallel()
		got := PickFields(obj, []string{"remitente.nombre"})
		rem, ok := got["remitente"].(map[string]any)
		if !ok || len(rem) != 1 || rem["nombre"] != "ABC" {
			t.Errorf("nested pick failed: %v", got)
		}
	})

	t.Run("array submask", func(t *testing.T) {
		t.Parallel()
		got := PickFields(obj, []string{"detalle.referencia"})
		arr, ok := got["detalle"].([]any)
		if !ok || len(arr) != 2 {
			t.Fatalf("detalle = %v", got["detalle"])
		}
		first := arr[0].(map[string]any)
		if _, hasPeso := first["pesoReal"]; hasPeso || first["referencia"] != "R1" {
			t.Errorf("array submask leaked fields: %v", first)
		}
	})

	t.Run("missing key skipped", func(t *testing.T) {
		t.Parallel()
		got := PickFields(obj, []string{"doesNotExist"})
		if len(got) != 0 {
			t.Errorf("expected empty, got %v", got)
		}
	})
}
