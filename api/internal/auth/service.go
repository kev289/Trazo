// Reglas de negocio del módulo auth: registro, login, logout y sesiones.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
)

// duracionSesion es cuánto dura una sesión desde el login. Pasado ese tiempo
// hay que volver a entrar.
const duracionSesion = 7 * 24 * time.Hour

// Límite de logins fallidos: 5 por correo cada 15 minutos.
const (
	maximoFallosLogin  = 5
	ventanaFallosLogin = 15 * time.Minute
)

var (
	// ErrCredenciales es el mismo error para "el correo no existe", "la
	// contraseña está mal" y "el usuario está desactivado". Si fueran mensajes
	// distintos, cualquiera podría averiguar qué correos tienen cuenta.
	ErrCredenciales = errors.New("correo o contraseña incorrectos")
)

// ErrDemasiadosIntentos dice cuánto hay que esperar para volver a intentar.
type ErrDemasiadosIntentos struct {
	Espera time.Duration
}

func (e *ErrDemasiadosIntentos) Error() string {
	return "demasiados intentos fallidos, espera unos minutos"
}

// ErrValidacion junta todos los campos inválidos (igual que en productos).
type ErrValidacion struct {
	Campos map[string]string
}

func (e *ErrValidacion) Error() string {
	return fmt.Sprintf("datos inválidos: %v", e.Campos)
}

// DatosRegistro es el cuerpo de POST /auth/registro.
type DatosRegistro struct {
	Empresa    string `json:"empresa"`
	Sede       string `json:"sede"` // opcional, por defecto "Sede principal"
	Nombre     string `json:"nombre"`
	Correo     string `json:"correo"`
	Contrasena string `json:"contrasena"`
}

// DatosLogin es el cuerpo de POST /auth/login.
type DatosLogin struct {
	Correo     string `json:"correo"`
	Contrasena string `json:"contrasena"`
}

// Referencia es un id con su nombre (organización o sede).
type Referencia struct {
	ID     uuid.UUID `json:"id"`
	Nombre string    `json:"nombre"`
}

// UsuarioPerfil es el usuario que se muestra en GET /me.
type UsuarioPerfil struct {
	ID     uuid.UUID  `json:"id"`
	Nombre string     `json:"nombre"`
	Correo *string    `json:"correo"`
	Rol    string     `json:"rol"`
	SedeID *uuid.UUID `json:"sede_id"`
}

// Perfil es la respuesta de GET /me, del login y del registro.
type Perfil struct {
	Usuario      UsuarioPerfil `json:"usuario"`
	Organizacion Referencia    `json:"organizacion"`
	Sede         *Referencia   `json:"sede"` // null si es admin de todas las sedes
}

// Service tiene las reglas de auth.
type Service struct {
	repo     *Repo
	intentos *limitador
	ahora    func() time.Time
}

func NewService(repo *Repo) *Service {
	return &Service{
		repo:     repo,
		intentos: nuevoLimitador(maximoFallosLogin, ventanaFallosLogin),
		ahora:    time.Now,
	}
}

// Registrar crea una empresa nueva con su admin y deja la sesión iniciada.
// Devuelve el token que va en la cookie.
//
// TODO(auth): el registro responde "correo_en_uso" si el correo ya existe, así
// que sí deja saber qué correos tienen cuenta. Para cerrarlo hace falta
// verificar el correo (mandar un enlace) antes de crear la empresa, y ponerle
// también un límite de intentos.
func (s *Service) Registrar(ctx context.Context, d DatosRegistro) (string, Perfil, error) {
	limpio, err := validarRegistro(d)
	if err != nil {
		return "", Perfil{}, err
	}

	orgID, usuarioID, err := s.repo.RegistrarEmpresa(ctx, limpio)
	if err != nil {
		return "", Perfil{}, err
	}

	token, err := s.nuevaSesion(ctx, orgID, usuarioID)
	if err != nil {
		return "", Perfil{}, err
	}
	perfil, err := s.repo.Perfil(ctx, orgID, usuarioID)
	return token, perfil, err
}

// Login revisa correo y contraseña y crea una sesión.
func (s *Service) Login(ctx context.Context, d DatosLogin) (string, Perfil, error) {
	correo, err := NormalizarCorreo(d.Correo)
	if err != nil {
		// Un correo mal escrito no puede tener cuenta: mismo error de siempre.
		return "", Perfil{}, ErrCredenciales
	}

	if bloqueado, espera := s.intentos.bloqueado(correo); bloqueado {
		return "", Perfil{}, &ErrDemasiadosIntentos{Espera: espera}
	}

	c, err := s.repo.Credenciales(ctx, correo)
	switch {
	case errors.Is(err, errCorreoNoExiste):
		contrasenaCorrecta(hashFalso(), d.Contrasena) // gastar el mismo tiempo (ver hashFalso)
		s.intentos.fallo(correo)
		return "", Perfil{}, ErrCredenciales
	case err != nil:
		return "", Perfil{}, err
	}

	// Se compara la contraseña aunque el usuario esté desactivado, para que
	// tarde lo mismo en todos los casos.
	ok := contrasenaCorrecta(c.ContrasenaHash, d.Contrasena)
	if !ok || !c.Activo {
		s.intentos.fallo(correo)
		return "", Perfil{}, ErrCredenciales
	}
	s.intentos.exito(correo)

	// Aprovechamos cada login para barrer las sesiones vencidas. Si falla no
	// es grave: solo queda basura en la tabla.
	if err := s.repo.BorrarSesionesVencidas(ctx); err != nil {
		log.Printf("auth: borrando sesiones vencidas: %v", err)
	}

	token, err := s.nuevaSesion(ctx, c.OrgID, c.UsuarioID)
	if err != nil {
		return "", Perfil{}, err
	}
	perfil, err := s.repo.Perfil(ctx, c.OrgID, c.UsuarioID)
	return token, perfil, err
}

// Logout borra la sesión del token. Si el token no existe no pasa nada.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.BorrarSesion(ctx, hashToken(token))
}

// SesionDeToken la usa el middleware: dice de quién es el token, o
// errSesionInvalida si no sirve.
func (s *Service) SesionDeToken(ctx context.Context, token string) (Sesion, error) {
	return s.repo.Sesion(ctx, hashToken(token))
}

// Perfil arma la respuesta de GET /me.
func (s *Service) Perfil(ctx context.Context, sesion Sesion) (Perfil, error) {
	return s.repo.Perfil(ctx, sesion.OrgID, sesion.UsuarioID)
}

// nuevaSesion genera un token al azar, guarda su hash y devuelve el token.
//
// rand.Text (Go 1.24+) da 26 caracteres con 128 bits de azar del sistema
// operativo: imposible de adivinar. El token original solo viaja en la cookie;
// en la base queda el hash.
func (s *Service) nuevaSesion(ctx context.Context, orgID, usuarioID uuid.UUID) (string, error) {
	token := rand.Text()
	expira := s.ahora().Add(duracionSesion)
	if err := s.repo.CrearSesion(ctx, hashToken(token), orgID, usuarioID, expira); err != nil {
		return "", err
	}
	return token, nil
}

// hashToken calcula el SHA-256 del token. Aquí basta SHA-256 (rápido) y no hace
// falta bcrypt (lento): el token ya tiene 128 bits de azar, así que no hay
// diccionario con el cual adivinarlo, como sí pasa con las contraseñas.
func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// validarRegistro limpia los datos, revisa todo y calcula el hash.
func validarRegistro(d DatosRegistro) (registroLimpio, error) {
	campos := map[string]string{}

	limpio := registroLimpio{
		Empresa: strings.TrimSpace(d.Empresa),
		Sede:    strings.TrimSpace(d.Sede),
		Nombre:  strings.TrimSpace(d.Nombre),
	}
	if limpio.Empresa == "" {
		campos["empresa"] = "es obligatorio"
	}
	if limpio.Sede == "" {
		limpio.Sede = "Sede principal"
	}
	if limpio.Nombre == "" {
		campos["nombre"] = "es obligatorio"
	}
	correo, err := NormalizarCorreo(d.Correo)
	if err != nil {
		campos["correo"] = err.Error()
	}
	limpio.Correo = correo
	if problema := ValidarContrasena(d.Contrasena); problema != "" {
		campos["contrasena"] = problema
	}
	if len(campos) > 0 {
		return registroLimpio{}, &ErrValidacion{Campos: campos}
	}

	hash, err := HashContrasena(d.Contrasena)
	if err != nil {
		return registroLimpio{}, err
	}
	limpio.ContrasenaHash = hash
	return limpio, nil
}
