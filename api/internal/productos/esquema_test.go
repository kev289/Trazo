package productos

import "testing"

// Prueba de tabla ("table-driven test"): una lista de casos y un solo for que
// los recorre. Es la forma más común de escribir tests en Go.
func TestValidarAtributos(t *testing.T) {
	esquema := []CampoEsquema{
		{Clave: "diametro_mm", Tipo: "numero", Requerido: true},
		{Clave: "material", Tipo: "texto"},
		{Clave: "rosca", Tipo: "opcion", Opciones: []string{"normal", "inversa"}},
	}

	casos := []struct {
		nombre    string
		atributos map[string]any
		problemas []string // claves que deberían salir con problema
	}{
		{"todo bien", map[string]any{"diametro_mm": 6.0, "material": "acero", "rosca": "inversa"}, nil},
		{"solo el obligatorio", map[string]any{"diametro_mm": 6.0}, nil},
		{"falta el obligatorio", map[string]any{"rosca": "normal"}, []string{"diametro_mm"}},
		{"número como texto", map[string]any{"diametro_mm": "6"}, []string{"diametro_mm"}},
		{"opción que no existe", map[string]any{"diametro_mm": 6.0, "rosca": "izquierda"}, []string{"rosca"}},
		{"atributo inventado", map[string]any{"diametro_mm": 6.0, "color": "rojo"}, []string{"color"}},
	}

	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			got := validarAtributos(esquema, c.atributos)
			if len(got) != len(c.problemas) {
				t.Fatalf("esperaba problemas en %v, obtuve %v", c.problemas, got)
			}
			for _, clave := range c.problemas {
				if _, ok := got[clave]; !ok {
					t.Errorf("esperaba un problema en %q, obtuve %v", clave, got)
				}
			}
		})
	}
}
