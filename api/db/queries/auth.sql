-- Consultas del módulo auth: registro de empresa, login y sesiones.
--
-- Ninguna consulta devuelve contrasena_hash salvo ObtenerCredenciales, que es
-- la única que lo necesita (para comparar en el login).

-- name: CrearOrganizacion :one
INSERT INTO organizaciones (nombre)
VALUES (@nombre)
RETURNING *;

-- name: CrearSede :one
INSERT INTO sedes (org_id, nombre)
VALUES (@org_id, @nombre)
RETURNING *;

-- La usan el registro (primer admin) y la gestión de usuarios.
-- name: CrearUsuario :one
INSERT INTO usuarios (org_id, sede_id, nombre, carnet, rol, correo, contrasena_hash)
VALUES (@org_id, @sede_id, @nombre, @carnet, @rol, @correo, @contrasena_hash)
RETURNING id, org_id, sede_id, nombre, carnet, rol, correo, activo, creado_en;

-- Login: busca por correo en todas las organizaciones (el correo es único en
-- todo Trazo).
-- name: ObtenerCredenciales :one
SELECT id, org_id, contrasena_hash, activo
FROM usuarios
WHERE correo = @correo;

-- name: CrearSesion :exec
INSERT INTO sesiones (token_hash, org_id, usuario_id, expira_en)
VALUES (@token_hash, @org_id, @usuario_id, @expira_en);

-- La usa el middleware en cada petición. Una sesión vencida o de un usuario
-- desactivado no devuelve nada, así que cuenta como "no hay sesión".
-- name: ObtenerSesion :one
SELECT s.usuario_id, s.org_id, u.rol, u.sede_id
FROM sesiones s
JOIN usuarios u ON u.org_id = s.org_id AND u.id = s.usuario_id
WHERE s.token_hash = @token_hash
  AND s.expira_en > now()
  AND u.activo;

-- name: BorrarSesion :exec
DELETE FROM sesiones
WHERE token_hash = @token_hash;

-- name: BorrarSesionesVencidas :exec
DELETE FROM sesiones
WHERE expira_en <= now();

-- name: BorrarSesionesDeUsuario :exec
DELETE FROM sesiones
WHERE org_id = @org_id AND usuario_id = @usuario_id;

-- GET /me: el usuario con el nombre de su organización y de su sede.
-- name: ObtenerPerfil :one
SELECT u.id, u.nombre, u.correo, u.rol, u.sede_id,
       o.id AS org_id, o.nombre AS org_nombre,
       s.nombre AS sede_nombre
FROM usuarios u
JOIN organizaciones o ON o.id = u.org_id
LEFT JOIN sedes s ON s.org_id = u.org_id AND s.id = u.sede_id
WHERE u.org_id = @org_id AND u.id = @usuario_id;
