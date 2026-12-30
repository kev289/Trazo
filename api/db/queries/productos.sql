-- Consultas del módulo productos. sqlc lee este archivo y genera una función
-- de Go por cada consulta (ver internal/platform/db/sqlcdb).
--
-- El comentario "name" le dice a sqlc cómo llamar la función y qué devuelve:
--   :one  -> una fila (error pgx.ErrNoRows si no hay ninguna)
--   :many -> una lista de filas
--
-- Todas filtran por org_id: una organización nunca ve los productos de otra.

-- name: CrearProducto :one
INSERT INTO productos (
    org_id, categoria_id, sku, nombre, unidad,
    atributos, stock_minimo, proveedor, codigo_barras
) VALUES (
    @org_id, @categoria_id, @sku, @nombre, @unidad,
    @atributos, @stock_minimo, @proveedor, @codigo_barras
)
RETURNING *;

-- name: ObtenerProducto :one
SELECT * FROM productos
WHERE org_id = @org_id AND id = @id;

-- Para el kiosco y el lector: el código puede ser el SKU o el código de
-- barras del fabricante. Si un código coincide con las dos cosas, gana el SKU.
-- name: ObtenerProductoPorCodigo :one
SELECT * FROM productos
WHERE org_id = @org_id AND (sku = @codigo::text OR codigo_barras = @codigo::text)
ORDER BY (sku = @codigo::text) DESC
LIMIT 1;

-- Paginación simple con LIMIT y OFFSET. El id al final del ORDER BY hace que
-- el orden sea siempre el mismo aunque dos productos se llamen igual.
-- name: ListarProductos :many
SELECT * FROM productos
WHERE org_id = @org_id
ORDER BY nombre, id
LIMIT @limite OFFSET @desde;

-- Búsqueda difusa con pg_trgm (tolera errores de escritura).
--   word_similarity(q, nombre) -> de 0 a 1, qué tanto se parece q a alguna
--                                 parte de nombre ("tornilo" vs "Tornillo M6")
--   ILIKE                      -> nombre contiene q (referencias como 202089)
-- 0.3 es el parecido mínimo; sale de probar ("gualla" vs "guaya" da 0.43).
-- Las funciones no usan el índice gin (ILIKE sí); para miles de productos no
-- importa. Si algún día pesa, se cambia por el operador <% con ese mismo umbral.
-- Los resultados más parecidos salen primero.
-- name: BuscarProductos :many
SELECT * FROM productos
WHERE org_id = @org_id
  AND (
       word_similarity(@q::text, nombre) >= 0.3
    OR word_similarity(@q::text, sku) >= 0.3
    OR nombre ILIKE '%' || @q::text || '%'
    OR sku ILIKE '%' || @q::text || '%'
    OR codigo_barras = @q::text
  )
ORDER BY greatest(word_similarity(@q::text, nombre), word_similarity(@q::text, sku)) DESC, nombre, id
LIMIT @limite OFFSET @desde;

-- Reemplaza todos los campos editables (PUT). org_id e id no cambian nunca.
-- name: ActualizarProducto :one
UPDATE productos SET
    categoria_id  = @categoria_id,
    sku           = @sku,
    nombre        = @nombre,
    unidad        = @unidad,
    atributos     = @atributos,
    stock_minimo  = @stock_minimo,
    proveedor     = @proveedor,
    codigo_barras = @codigo_barras
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- Cuánto hay del producto en cada sede (para el detalle).
-- name: ExistenciasDeProducto :many
SELECT e.sede_id, s.nombre AS sede_nombre, e.cantidad, e.ubicacion, e.actualizado_en
FROM existencias e
JOIN sedes s ON s.org_id = e.org_id AND s.id = e.sede_id
WHERE e.org_id = @org_id AND e.producto_id = @producto_id
ORDER BY s.nombre;

-- El esquema de atributos de una categoría, para validar los atributos del
-- producto. Vive aquí porque por ahora solo lo usa productos; cuando exista el
-- módulo de categorías se puede mover allá.
-- name: ObtenerEsquemaCategoria :one
SELECT esquema FROM categorias
WHERE org_id = @org_id AND id = @id;
