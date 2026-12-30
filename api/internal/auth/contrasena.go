package auth

import (
	"errors"
	"net/mail"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// costoBcrypt dice cuánto trabajo cuesta calcular un hash. Cada +1 duplica el
// tiempo: 12 tarda unos 200-300 ms, nada para un login y muchísimo para alguien
// que quiera probar millones de contraseñas robadas.
const costoBcrypt = 12

const (
	largoMinimoContrasena = 8
	// bcrypt solo mira los primeros 72 bytes; con más, Go devuelve error.
	largoMaximoContrasena = 72
)

// HashContrasena convierte la contraseña en un hash bcrypt para guardar en la
// base. bcrypt genera una sal al azar y la mete dentro del mismo texto, así que
// dos usuarios con la misma contraseña quedan con hashes distintos.
func HashContrasena(contrasena string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(contrasena), costoBcrypt)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// contrasenaCorrecta compara una contraseña con su hash. bcrypt lee la sal y el
// costo del propio hash.
func contrasenaCorrecta(hash, contrasena string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(contrasena)) == nil
}

// hashFalso se usa cuando el correo no existe: igual comparamos contra algo,
// para que el login tarde lo mismo exista o no el correo. Si respondiéramos más
// rápido cuando no existe, midiendo el tiempo se podría saber qué correos
// están registrados. sync.OnceValue lo calcula una sola vez, la primera vez.
var hashFalso = sync.OnceValue(func() string {
	h, err := HashContrasena("contraseña-que-nadie-tiene")
	if err != nil {
		panic(err) // solo falla si el costo es inválido: error de programación
	}
	return h
})

// ValidarContrasena revisa el largo. Devuelve el problema o "" si está bien.
func ValidarContrasena(c string) string {
	switch {
	case len([]rune(c)) < largoMinimoContrasena:
		return "tiene que tener al menos 8 caracteres"
	case len(c) > largoMaximoContrasena:
		return "es demasiado larga (máximo 72 bytes)"
	}
	return ""
}

// ErrCorreoInvalido se devuelve cuando el texto no parece un correo.
var ErrCorreoInvalido = errors.New("no es un correo válido")

// NormalizarCorreo quita espacios, pasa a minúsculas y revisa que sea un correo
// simple (ana@empresa.com, sin nombre ni <>).
func NormalizarCorreo(correo string) (string, error) {
	c := strings.ToLower(strings.TrimSpace(correo))
	dir, err := mail.ParseAddress(c)
	if err != nil || dir.Address != c {
		return "", ErrCorreoInvalido
	}
	return c, nil
}
