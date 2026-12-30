-- Tablas base de Trazo (v1): organizaciones, sedes, usuarios, categorías,
-- productos, existencias y movimientos.
--
-- Ideas que se repiten en todo el archivo:
--
-- 1. Multiempresa: casi todas las tablas tienen org_id. Así una sola base
--    sirve a varias organizaciones y cada consulta filtra por su org_id.
--
-- 2. Llaves foráneas compuestas (org_id, id): cuando una tabla apunta a otra
--    de la misma organización (por ejemplo, un producto a su categoría), la
--    llave foránea incluye el org_id. Así la base no deja que un producto de la
--    empresa A apunte a una categoría de la empresa B, aunque el código tenga
--    un error. Para eso cada tabla "padre" declara UNIQUE (org_id, id).
--
-- 3. Nada se borra en cascada. Los movimientos son el historial del
--    inventario; borrar un producto o una sede no puede llevarse ese
--    historial por delante. Si se intenta, Postgres lo rechaza.

-- +goose Up

-- Una empresa o negocio que usa Trazo.
CREATE TABLE organizaciones (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    nombre    text NOT NULL,
    creado_en timestamptz NOT NULL DEFAULT now()
);

-- Cada lugar físico de una organización donde se guarda inventario.
CREATE TABLE sedes (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id    uuid NOT NULL REFERENCES organizaciones (id),
    nombre    text NOT NULL,
    creado_en timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, nombre),  -- no dos sedes con el mismo nombre en una organización
    UNIQUE (org_id, id)       -- lo usan las llaves foráneas compuestas (idea 2)
);

-- Personas que usan Trazo. Los datos de inicio de sesión (correo, contraseña)
-- se agregan en otra migración cuando se haga el módulo de auth.
CREATE TABLE usuarios (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id    uuid NOT NULL REFERENCES organizaciones (id),
    sede_id   uuid,                 -- null solo para un admin de todas las sedes
    nombre    text NOT NULL,
    carnet    text,                 -- código del carnet para el kiosco
    rol       text NOT NULL CHECK (rol IN ('admin', 'operario')),
    creado_en timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, sede_id) REFERENCES sedes (org_id, id),
    UNIQUE (org_id, carnet),        -- un carnet identifica a una sola persona
    UNIQUE (org_id, id),
    -- Un operario siempre trabaja en una sede; solo el admin puede no tenerla.
    CONSTRAINT usuarios_operario_con_sede CHECK (rol = 'admin' OR sede_id IS NOT NULL)
);

-- Tipos de producto. "esquema" dice qué atributos pide cada tipo, por ejemplo
-- tornillería pide diámetro, largo, rosca y cabeza (ver docs/especificacion.md).
CREATE TABLE categorias (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id    uuid NOT NULL REFERENCES organizaciones (id),
    nombre    text NOT NULL,
    esquema   jsonb NOT NULL DEFAULT '[]',
    creado_en timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, nombre),
    UNIQUE (org_id, id),
    -- El esquema es una lista de campos: tiene que ser un arreglo JSON.
    CONSTRAINT categorias_esquema_es_arreglo CHECK (jsonb_typeof(esquema) = 'array')
);

-- Catálogo único de productos de la organización. El mismo producto existe una
-- sola vez aunque esté en varias sedes; cuánto hay en cada sede va en existencias.
CREATE TABLE productos (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id        uuid NOT NULL REFERENCES organizaciones (id),
    categoria_id  uuid,
    sku           text NOT NULL,
    nombre        text NOT NULL,
    unidad        text NOT NULL,               -- und, caja, litro, metro...
    atributos     jsonb NOT NULL DEFAULT '{}', -- valores según el esquema de la categoría
    stock_minimo  numeric NOT NULL DEFAULT 0 CHECK (stock_minimo >= 0),
    proveedor     text,
    codigo_barras text,                        -- EAN del fabricante, si tiene
    creado_en     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, categoria_id) REFERENCES categorias (org_id, id),
    UNIQUE (org_id, sku),
    UNIQUE (org_id, codigo_barras),            -- varios null están permitidos
    UNIQUE (org_id, id),
    -- Los atributos son pares clave: valor, así que tienen que ser un objeto JSON.
    CONSTRAINT productos_atributos_es_objeto CHECK (jsonb_typeof(atributos) = 'object')
);

-- Cuánto hay de cada producto en cada sede. Es un resumen: solo cambia dentro
-- de la misma transacción que inserta un movimiento (los movimientos mandan).
CREATE TABLE existencias (
    org_id         uuid NOT NULL REFERENCES organizaciones (id),
    producto_id    uuid NOT NULL,
    sede_id        uuid NOT NULL,
    cantidad       numeric NOT NULL DEFAULT 0,
    ubicacion      text,                       -- estante, por ejemplo C0706
    actualizado_en timestamptz NOT NULL DEFAULT now(),
    -- Llave primaria compuesta: hay una sola fila por cada pareja producto + sede.
    PRIMARY KEY (producto_id, sede_id),
    FOREIGN KEY (org_id, producto_id) REFERENCES productos (org_id, id),
    FOREIGN KEY (org_id, sede_id) REFERENCES sedes (org_id, id),
    -- Por ahora no se permite stock negativo (decisión revisable en la especificación).
    CONSTRAINT existencias_cantidad_no_negativa CHECK (cantidad >= 0)
);

-- Historial de todo lo que entra y sale. Es la fuente de verdad del inventario.
-- Convención: cantidad positiva = entra a la sede, negativa = sale de la sede.
CREATE TABLE movimientos (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id             uuid NOT NULL REFERENCES organizaciones (id),
    producto_id        uuid NOT NULL,
    sede_id            uuid NOT NULL,
    usuario_id         uuid NOT NULL,
    tipo               text NOT NULL CHECK (tipo IN ('entrada', 'salida', 'ajuste', 'transferencia')),
    cantidad           numeric NOT NULL,
    nota               text,
    transferencia_id   uuid,  -- une la salida de una sede con la entrada en la otra
    clave_idempotencia text NOT NULL,
    creado_en          timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, producto_id) REFERENCES productos (org_id, id),
    FOREIGN KEY (org_id, sede_id) REFERENCES sedes (org_id, id),
    FOREIGN KEY (org_id, usuario_id) REFERENCES usuarios (org_id, id),
    -- Idempotencia: el cliente genera una clave única por movimiento. Si la red
    -- falla y reintenta con la misma clave, la base rechaza el duplicado y el
    -- stock no se descuenta dos veces.
    CONSTRAINT movimientos_idempotencia UNIQUE (org_id, clave_idempotencia),
    -- El signo de la cantidad tiene que cuadrar con el tipo.
    CONSTRAINT movimientos_signo_segun_tipo CHECK (
        (tipo = 'entrada' AND cantidad > 0)
        OR (tipo = 'salida' AND cantidad < 0)
        OR (tipo IN ('ajuste', 'transferencia') AND cantidad <> 0)
    ),
    -- Solo las transferencias llevan transferencia_id, y todas lo llevan.
    CONSTRAINT movimientos_transferencia_con_id CHECK (
        (tipo = 'transferencia') = (transferencia_id IS NOT NULL)
    )
);

-- Índices: aceleran las búsquedas más comunes.

-- Historial de un producto, del más reciente al más antiguo.
CREATE INDEX movimientos_producto_fecha ON movimientos (org_id, producto_id, creado_en DESC);
-- Historial de una sede.
CREATE INDEX movimientos_sede_fecha ON movimientos (org_id, sede_id, creado_en DESC);
-- Encontrar las dos filas de una transferencia.
CREATE INDEX movimientos_transferencia ON movimientos (transferencia_id) WHERE transferencia_id IS NOT NULL;
-- Ver todo lo que hay en una sede (la llave primaria empieza por producto, no por sede).
CREATE INDEX existencias_sede ON existencias (sede_id);
-- Búsqueda difusa con pg_trgm: tolera errores de escritura en nombre y SKU.
CREATE INDEX productos_nombre_trgm ON productos USING gin (nombre gin_trgm_ops);
CREATE INDEX productos_sku_trgm ON productos USING gin (sku gin_trgm_ops);

-- +goose Down

-- Se borran en orden inverso: primero las tablas que apuntan a otras.
-- Los índices se borran solos junto con su tabla.
DROP TABLE IF EXISTS movimientos;
DROP TABLE IF EXISTS existencias;
DROP TABLE IF EXISTS productos;
DROP TABLE IF EXISTS categorias;
DROP TABLE IF EXISTS usuarios;
DROP TABLE IF EXISTS sedes;
DROP TABLE IF EXISTS organizaciones;
