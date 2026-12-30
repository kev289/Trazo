package productos

import (
	"fmt"
	"slices"
)

// CampoEsquema es un campo de la plantilla de una categoría, por ejemplo:
//
//	{"clave": "diametro_mm", "etiqueta": "Diámetro", "tipo": "numero", "requerido": true}
type CampoEsquema struct {
	Clave     string   `json:"clave"`
	Etiqueta  string   `json:"etiqueta"`
	Tipo      string   `json:"tipo"` // "numero", "texto" u "opcion"
	Requerido bool     `json:"requerido"`
	Opciones  []string `json:"opciones"` // solo para tipo "opcion"
}

// validarAtributos revisa los atributos de un producto contra el esquema de su
// categoría y devuelve un mapa campo -> problema (vacío si todo está bien).
//
// Es una función pura (no toca la base ni la red), así que se prueba fácil:
// ver esquema_test.go.
func validarAtributos(esquema []CampoEsquema, atributos map[string]any) map[string]string {
	problemas := map[string]string{}
	conocidos := map[string]bool{}

	for _, campo := range esquema {
		conocidos[campo.Clave] = true

		valor, viene := atributos[campo.Clave]
		if !viene || valor == nil {
			if campo.Requerido {
				problemas[campo.Clave] = "es obligatorio"
			}
			continue
		}

		// encoding/json convierte los números de JSON en float64 y los textos
		// en string; por eso preguntamos por esos tipos.
		switch campo.Tipo {
		case "numero":
			if _, ok := valor.(float64); !ok {
				problemas[campo.Clave] = "tiene que ser un número"
			}
		case "texto":
			if _, ok := valor.(string); !ok {
				problemas[campo.Clave] = "tiene que ser un texto"
			}
		case "opcion":
			texto, ok := valor.(string)
			if !ok || !slices.Contains(campo.Opciones, texto) {
				problemas[campo.Clave] = fmt.Sprintf("tiene que ser una de estas opciones: %v", campo.Opciones)
			}
		default:
			// TODO: cuando exista el módulo de categorías, validar ahí que el
			// tipo sea conocido al crear la categoría. Mientras tanto, un tipo
			// desconocido no se revisa.
		}
	}

	// Atributos que el esquema no pide: se rechazan para que el catálogo no se
	// llene de claves inventadas o mal escritas ("diametro" vs "diametro_mm").
	for clave := range atributos {
		if !conocidos[clave] {
			problemas[clave] = "la categoría no tiene este atributo"
		}
	}
	return problemas
}
