-- Autenticación: credenciales de los usuarios y sesiones.
--
-- Decisiones (más detalle en docs/especificacion.md, sección de decisiones):
--
-- 1. El correo es único en TODO Trazo, no por organización. Así el login es
--    solo correo + contraseña, sin pedir "código de empresa". El costo: una
--    persona que trabaje en dos empresas necesita dos correos.
--
-- 2. La contraseña nunca se guarda: se guarda su hash bcrypt (incluye la sal).
--
-- 3. Sesiones en el servidor: la cookie lleva un token al azar y aquí se guarda
--    solo el hash SHA-256 de ese token. Si alguien roba una copia de la base,
--    no puede usar las sesiones, porque no tiene los tokens originales.
--
-- 4. Los usuarios no se borran, se desactivan (activo = false). Sus
--    movimientos siguen apuntando a ellos y el historial queda completo.

-- +goose Up

ALTER TABLE usuarios
    ADD COLUMN correo          text,
    ADD COLUMN contrasena_hash text,
    ADD COLUMN activo          boolean NOT NULL DEFAULT true,
    -- El código guarda el correo en minúsculas; la base lo exige para que
    -- "Ana@x.com" y "ana@x.com" no sean dos cuentas distintas.
    ADD CONSTRAINT usuarios_correo_minusculas CHECK (correo = lower(correo)),
    ADD CONSTRAINT usuarios_correo_unico UNIQUE (correo),
    -- Correo y contraseña van juntos: o están los dos o no está ninguno.
    -- Un operario sin correo solo podrá entrar por carnet en el kiosco.
    ADD CONSTRAINT usuarios_correo_con_contrasena CHECK ((correo IS NULL) = (contrasena_hash IS NULL)),
    -- El admin siempre entra con correo y contraseña.
    ADD CONSTRAINT usuarios_admin_con_correo CHECK (rol <> 'admin' OR correo IS NOT NULL);

CREATE TABLE sesiones (
    token_hash bytea PRIMARY KEY,        -- SHA-256 del token que va en la cookie
    org_id     uuid NOT NULL REFERENCES organizaciones (id),
    usuario_id uuid NOT NULL,
    creado_en  timestamptz NOT NULL DEFAULT now(),
    expira_en  timestamptz NOT NULL,
    -- Llave compuesta (idea 2 de la migración 0002): la sesión y su usuario
    -- son siempre de la misma organización.
    FOREIGN KEY (org_id, usuario_id) REFERENCES usuarios (org_id, id)
);

-- Borrar las sesiones de un usuario (al desactivarlo) y limpiar las vencidas.
CREATE INDEX sesiones_usuario ON sesiones (usuario_id);
CREATE INDEX sesiones_expira ON sesiones (expira_en);

-- +goose Down

DROP TABLE IF EXISTS sesiones;
ALTER TABLE usuarios
    DROP CONSTRAINT IF EXISTS usuarios_admin_con_correo,
    DROP CONSTRAINT IF EXISTS usuarios_correo_con_contrasena,
    DROP CONSTRAINT IF EXISTS usuarios_correo_unico,
    DROP CONSTRAINT IF EXISTS usuarios_correo_minusculas,
    DROP COLUMN IF EXISTS activo,
    DROP COLUMN IF EXISTS contrasena_hash,
    DROP COLUMN IF EXISTS correo;
