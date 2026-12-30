package auth

import (
	"sync"
	"time"
)

// limitador cuenta los logins fallidos por correo y bloquea el correo un rato
// cuando hay demasiados. Así nadie puede probar miles de contraseñas seguidas
// contra la misma cuenta.
//
// Vive en memoria: si se reinicia el servidor, los contadores vuelven a cero, y
// si algún día hay varias copias del servidor, cada una cuenta por su lado.
// TODO(auth): cuando haya más de un servidor, mover los contadores a Postgres
// o Redis, y sumar un límite por IP.
type limitador struct {
	mu        sync.Mutex // protege fallos: muchas peticiones llegan a la vez
	fallos    map[string]*registroFallos
	maximo    int           // fallos permitidos dentro de la ventana
	ventana   time.Duration // cuánto dura el bloqueo
	ahora     func() time.Time
	limpiezas int
}

type registroFallos struct {
	cantidad int
	desde    time.Time // cuándo empezó a contar la ventana
}

func nuevoLimitador(maximo int, ventana time.Duration) *limitador {
	return &limitador{
		fallos:  map[string]*registroFallos{},
		maximo:  maximo,
		ventana: ventana,
		ahora:   time.Now,
	}
}

// bloqueado dice si el correo ya gastó sus intentos y cuánto falta para que
// se libere.
func (l *limitador) bloqueado(clave string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock() // defer: el candado se suelta pase lo que pase

	r, ok := l.fallos[clave]
	if !ok {
		return false, 0
	}
	fin := r.desde.Add(l.ventana)
	if l.ahora().After(fin) {
		delete(l.fallos, clave) // la ventana ya pasó: empieza de cero
		return false, 0
	}
	return r.cantidad >= l.maximo, fin.Sub(l.ahora())
}

// fallo suma un intento fallido.
func (l *limitador) fallo(clave string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	r, ok := l.fallos[clave]
	if !ok || l.ahora().After(r.desde.Add(l.ventana)) {
		r = &registroFallos{desde: l.ahora()}
		l.fallos[clave] = r
	}
	r.cantidad++

	// Cada 1000 fallos, barre las entradas vencidas para que el mapa no crezca
	// para siempre si alguien prueba muchos correos distintos.
	l.limpiezas++
	if l.limpiezas >= 1000 {
		l.limpiezas = 0
		for k, v := range l.fallos {
			if l.ahora().After(v.desde.Add(l.ventana)) {
				delete(l.fallos, k)
			}
		}
	}
}

// exito borra el contador: entró bien, así que los fallos anteriores no cuentan.
func (l *limitador) exito(clave string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fallos, clave)
}
