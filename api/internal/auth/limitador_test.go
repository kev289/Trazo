package auth

import (
	"testing"
	"time"
)

// Test sin base de datos: el reloj es falso (ahora) para no esperar 15 minutos.
func TestLimitador(t *testing.T) {
	reloj := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	l := nuevoLimitador(3, 10*time.Minute)
	l.ahora = func() time.Time { return reloj }

	for i := 0; i < 3; i++ {
		if b, _ := l.bloqueado("ana@x.com"); b {
			t.Fatalf("bloqueado después de %d fallos, el máximo es 3", i)
		}
		l.fallo("ana@x.com")
	}
	if b, espera := l.bloqueado("ana@x.com"); !b || espera != 10*time.Minute {
		t.Fatalf("esperaba bloqueo de 10 min, quedó bloqueado=%v espera=%v", b, espera)
	}
	if b, _ := l.bloqueado("otro@x.com"); b {
		t.Fatal("un correo no debe bloquear a otro")
	}

	reloj = reloj.Add(11 * time.Minute) // pasa la ventana
	if b, _ := l.bloqueado("ana@x.com"); b {
		t.Fatal("la ventana ya pasó, no debería seguir bloqueado")
	}

	l.fallo("ana@x.com")
	l.exito("ana@x.com")
	if _, ok := l.fallos["ana@x.com"]; ok {
		t.Fatal("un login bueno debe borrar los fallos")
	}
}
