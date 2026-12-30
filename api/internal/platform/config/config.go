// Carga de configuración desde variables de entorno.
package config

import (
	"errors"
	"os"
)

// Config tiene todo lo que la API necesita saber del entorno donde corre.
type Config struct {
	Port        string // puerto HTTP, por defecto 8080
	DatabaseURL string // cadena de conexión a Postgres (obligatoria)
}

// Load lee las variables de entorno. Devuelve error si falta algo obligatorio,
// así el servidor falla al arrancar y no a la primera petición.
func Load() (Config, error) {
	cfg := Config{
		Port:        os.Getenv("PORT"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("falta la variable de entorno DATABASE_URL (ver api/.env.example)")
	}
	return cfg, nil
}
