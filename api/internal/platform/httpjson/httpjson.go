// Package httpjson tiene ayudas para leer y escribir JSON en los handlers.
// Lo comparten todos los módulos para que las respuestas tengan la misma forma.
package httpjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
)

// tamanoMaximoCuerpo limita el cuerpo de una petición a 1 MB para que nadie
// pueda mandar un JSON gigante y llenar la memoria del servidor.
const tamanoMaximoCuerpo = 1 << 20

// Error es la forma de todas las respuestas de error de la API:
//
//	{"codigo": "sku_repetido", "mensaje": "ya existe un producto con ese SKU"}
//
// "codigo" es fijo y lo puede leer el frontend; "mensaje" es para personas.
// "detalles" lista los campos inválidos cuando el error es de validación.
type Error struct {
	Codigo   string            `json:"codigo"`
	Mensaje  string            `json:"mensaje"`
	Detalles map[string]string `json:"detalles,omitempty"`
}

// Write responde con el código de estado y el valor convertido a JSON.
func Write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// Ya mandamos el código de estado, así que solo queda dejarlo en el log.
		log.Printf("httpjson: escribiendo respuesta: %v", err)
	}
}

// WriteError responde un error con la forma de Error.
func WriteError(w http.ResponseWriter, status int, codigo, mensaje string) {
	Write(w, status, Error{Codigo: codigo, Mensaje: mensaje})
}

// Decode lee el cuerpo JSON de la petición en dst.
// Rechaza campos que no existen en dst (así un error de tipeo como "nombr" no
// pasa en silencio) y cuerpos con más de un objeto JSON.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, tamanoMaximoCuerpo)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("el cuerpo no es un JSON válido: %w", err)
	}
	// Si después del primer objeto queda algo más, el cuerpo está mal formado.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("el cuerpo debe tener un solo objeto JSON")
	}
	return nil
}
