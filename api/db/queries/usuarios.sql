-- Consultas de la gestión de usuarios (solo para el admin).
-- Todas filtran por org_id: un admin solo ve y toca los usuarios de su empresa.

-- name: ListarUsuarios :many
SELECT id, org_id, sede_id, nombre, carnet, rol, correo, activo, creado_en
FROM usuarios
WHERE org_id = @org_id
ORDER BY nombre, id;

-- name: DesactivarUsuario :one
UPDATE usuarios
SET activo = false
WHERE org_id = @org_id AND id = @id
RETURNING id, org_id, sede_id, nombre, carnet, rol, correo, activo, creado_en;
