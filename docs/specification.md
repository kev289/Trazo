# Especificación de Trazo

Documento vivo. Recoge qué es Trazo, qué entra en cada versión, cómo se modelan los datos y por qué se tomó cada decisión. Se actualiza cada vez que algo cambia.

## Contenido

1. [Problema](#1-problema)
2. [Para quién es](#2-para-quién-es)
3. [Qué lo hace distinto](#3-qué-lo-hace-distinto)
4. [Alcance por versiones](#4-alcance-por-versiones)
5. [Fuera de alcance](#5-fuera-de-alcance)
6. [Modelo de datos](#6-modelo-de-datos)
7. [Reglas del dominio](#7-reglas-del-dominio)
8. [Arquitectura](#8-arquitectura)
9. [API](#9-api)
10. [Formas de registro](#10-formas-de-registro)
11. [Búsqueda](#11-búsqueda)
12. [Etiquetas](#12-etiquetas)
13. [Plan de avance](#13-plan-de-avance)
14. [Decisiones](#14-decisiones)
15. [Pendientes e ideas por mejorar](#15-pendientes-e-ideas-por-mejorar)

---

## 1. Problema

Muchos inventarios de consumibles (papel, tinta, jabón, repuestos, tornillería, insumos de mantenimiento) se llevan en Excel o en papel. Eso deja tres preguntas sin respuesta clara:

- **Qué hay**: el stock real casi nunca coincide con la hoja.
- **Quién gastó qué**: no queda registro de quién sacó un producto, cuándo ni para qué.
- **Qué comprar**: las compras se hacen cuando algo ya se acabó.

El problema de fondo no es la falta de una herramienta sino que **la gente no registra**. Registrar una salida toma tiempo, el operario tiene las manos ocupadas o no tiene a la mano el medio para hacerlo, y termina por no hacerlo.

## 2. Para quién es

- Áreas administrativas de empresas medianas y grandes (papelería, aseo, cafetería).
- Áreas de mantenimiento (repuestos, tornillería, herramientas consumibles), muchas veces repartidas en varias sedes.
- Negocios pequeños con insumos que se gastan a diario (consultorios odontológicos, barberías, talleres).

Roles dentro de una organización:

| Rol | Puede |
|-----|-------|
| `admin` | Ver y gestionar todas las sedes, catálogo, usuarios y reportes |
| `operario` | Registrar movimientos y consultar stock solo en su sede |

## 3. Qué lo hace distinto

**Varias formas de registrar la misma salida**, para que no haya excusa para no hacerlo:

1. **QR con la cámara del celular**: cada producto tiene una URL; se escanea, se pone la cantidad y listo.
2. **Kiosco fijo con lector de código de barras USB**: para lugares donde no se permiten celulares. El lector funciona como teclado.
3. **Carnet + producto + cantidad**: el operario se identifica con su carnet, escanea el producto y digita la cantidad.

Las tres terminan en la misma llamada (`POST /movimientos`). El flujo tiene que poder completarse **solo con lector y teclado**, sin mouse ni pantalla táctil.

A eso se suman los **conteos físicos**: se compara lo que hay en el estante con lo que dice el sistema y se muestran las diferencias por sede. Así se ve dónde no se está registrando.

Otros puntos que lo separan de una hoja de cálculo:

- Búsqueda que tolera errores de escritura y nombres parecidos.
- Atributos por tipo de producto (no es lo mismo un tornillo que una resma de papel).
- Más adelante: llenar el producto escaneando la caja y ver la pieza en 3D con sus medidas.

## 4. Alcance por versiones

Las tres versiones juntas forman el MVP completo. Después se muestra a clientes, se recoge lo que piden y de ahí salen las siguientes fases. La v1 se puede mostrar de manera informal apenas funcione, sin esperar las otras dos.

### v1: núcleo del inventario

- Organizaciones y sedes.
- Usuarios con rol y sede.
- Categorías con **plantilla de atributos** (esquema en `jsonb`). Ejemplo: la categoría *tornillería* pide diámetro, largo, tipo de rosca y tipo de cabeza.
- Productos como **catálogo único** de la organización.
- Existencias por producto y sede, con ubicación (estante, por ejemplo `C0706`).
- Movimientos: entrada, salida, ajuste y transferencia entre sedes.
- Registro por QR, kiosco y carnet.
- Alerta de stock mínimo.
- Búsqueda difusa con `pg_trgm`.
- Generación e impresión de etiquetas.
- Conteos físicos y reporte de diferencias.

### v2: registro asistido

- **Escaneo de cajas** para llenar los datos de un producto nuevo:
  1. Primero el código de barras del fabricante (EAN), si lo tiene.
  2. Luego OCR gratuito (Tesseract o PaddleOCR) sobre la cara de la caja con más información.
  3. Parseo por reglas de textos conocidos, por ejemplo `M6 x 20 DIN 933` → diámetro 6 mm, largo 20 mm, norma DIN 933.
  4. Un modelo de visión barato solo como respaldo cuando lo anterior no alcanza.
  5. **El operario confirma** antes de guardar. Nada se guarda solo.
- **Búsqueda por foto**: se toma foto de una pieza y se buscan productos parecidos con embeddings de imagen.

### v3: visor 3D

- Vista 3D de la pieza en el navegador (React Three Fiber).
- Etiquetas ancladas a puntos del modelo que muestran los atributos del producto: diámetro, largo, rosca normal o inversa, tipo de cabeza.
- **Las medidas no salen del escaneo 3D.** Salen de los atributos que se ingresan al registrar el producto. El modelo es solo la forma; al registrar, se ancla cada atributo a un punto del modelo.
- Camino para obtener el modelo: foto 360° con regla → fotogrametría o Gaussian splatting.

## 5. Fuera de alcance

- **WMS**: picking, packing, rutas de despacho y órdenes de salida a clientes. Trazo es un IMS: dice qué hay, dónde y quién lo movió.
- Ubicaciones finas (pasillo, nivel, posición) más allá del campo de ubicación por estante. Queda como posible extra.
- Contabilidad, órdenes de compra y facturación.

## 6. Modelo de datos

```
organizaciones 1──* sedes
organizaciones 1──* usuarios *──1 sedes
organizaciones 1──* categorias 1──* productos
productos      1──* existencias *──1 sedes
productos      1──* movimientos *──1 sedes
usuarios       1──* movimientos
```

Borrador del SQL (PostgreSQL). La versión vigente está en `api/db/migrations/0002_tablas_base.sql`; si difieren, manda la migración.

```sql
CREATE TABLE organizaciones (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    nombre     text NOT NULL,
    creado_en  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sedes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL REFERENCES organizaciones(id),
    nombre     text NOT NULL,
    UNIQUE (org_id, nombre)
);

CREATE TABLE usuarios (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL REFERENCES organizaciones(id),
    sede_id    uuid REFERENCES sedes(id),          -- null para admin de todas las sedes
    nombre     text NOT NULL,
    carnet     text,                                -- código del carnet para el kiosco
    rol        text NOT NULL CHECK (rol IN ('admin', 'operario')),
    UNIQUE (org_id, carnet)
);

CREATE TABLE categorias (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL REFERENCES organizaciones(id),
    nombre     text NOT NULL,
    esquema    jsonb NOT NULL DEFAULT '[]'          -- campos que pide la categoría
);

CREATE TABLE productos (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       uuid NOT NULL REFERENCES organizaciones(id),
    categoria_id uuid REFERENCES categorias(id),
    sku          text NOT NULL,
    nombre       text NOT NULL,
    unidad       text NOT NULL,                     -- und, caja, litro, metro...
    atributos    jsonb NOT NULL DEFAULT '{}',       -- valores según el esquema de la categoría
    stock_minimo numeric NOT NULL DEFAULT 0,
    proveedor    text,
    codigo_barras text,                             -- EAN del fabricante si existe
    UNIQUE (org_id, sku)
);

CREATE TABLE existencias (
    producto_id uuid NOT NULL REFERENCES productos(id),
    sede_id     uuid NOT NULL REFERENCES sedes(id),
    cantidad    numeric NOT NULL DEFAULT 0,
    ubicacion   text,                               -- ej. C0706
    PRIMARY KEY (producto_id, sede_id)
);

CREATE TABLE movimientos (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id            uuid NOT NULL REFERENCES organizaciones(id),
    producto_id       uuid NOT NULL REFERENCES productos(id),
    sede_id           uuid NOT NULL REFERENCES sedes(id),
    usuario_id        uuid NOT NULL REFERENCES usuarios(id),
    tipo              text NOT NULL CHECK (tipo IN ('entrada', 'salida', 'ajuste', 'transferencia')),
    cantidad          numeric NOT NULL,             -- positiva entra, negativa sale
    nota              text,
    transferencia_id  uuid,                         -- agrupa la salida y la entrada de una transferencia
    clave_idempotencia text NOT NULL,
    creado_en         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, clave_idempotencia)
);

CREATE INDEX productos_nombre_trgm ON productos USING gin (nombre gin_trgm_ops);
CREATE INDEX productos_sku_trgm    ON productos USING gin (sku gin_trgm_ops);
```

Ejemplo de `categorias.esquema` y `productos.atributos`:

```jsonc
// esquema de la categoría "Tornillería"
[
  { "clave": "diametro_mm", "etiqueta": "Diámetro", "tipo": "numero", "requerido": true },
  { "clave": "largo_mm",    "etiqueta": "Largo",    "tipo": "numero", "requerido": true },
  { "clave": "rosca",       "etiqueta": "Rosca",    "tipo": "opcion", "opciones": ["normal", "inversa"] },
  { "clave": "cabeza",      "etiqueta": "Cabeza",   "tipo": "opcion", "opciones": ["hexagonal", "allen", "phillips", "plana"] }
]

// atributos de un producto de esa categoría
{ "diametro_mm": 3, "largo_mm": 20, "rosca": "inversa", "cabeza": "allen" }
```

## 7. Reglas del dominio

- **Los movimientos son la fuente de verdad.** `existencias` es un resumen. Solo cambia dentro de la misma transacción que inserta el movimiento; ningún endpoint la edita directamente.
- **Transferencia** entre sedes = una salida en la sede origen + una entrada en la sede destino, en una sola transacción y con el mismo `transferencia_id`. Las dos filas llevan `tipo = transferencia`; el signo de la cantidad dice cuál sale (negativa) y cuál entra (positiva). Más adelante se puede agregar un estado "en tránsito".
- **Idempotencia**: cada movimiento lleva una clave única generada por el cliente. Si la red falla y el cliente reintenta, la base rechaza el duplicado y no se descuenta dos veces.
- **Permisos por sede**: un operario solo registra y consulta en su sede. El admin ve todas.
- **Stock negativo**: por defecto no se permite una salida mayor al stock. Si pasa, se registra como ajuste con nota (decisión revisable).
- **Conteo físico**: se guarda la cantidad contada; la diferencia contra el sistema se registra como un movimiento de `ajuste`, de modo que el historial siempre explica el stock actual.

## 8. Arquitectura

```
trazo/
├── api/   Go: monolito modular
└── web/   React + Vite: PWA
```

### Backend (api/)

- Go con `net/http` de la librería estándar. Si el enrutamiento crece, migrar a `chi`.
- **Monolito modular**: cada módulo (`productos`, `movimientos`, `sedes`, `auth`, `alertas`) vive en su propio paquete con tres capas:

```
handler.go   HTTP: lee la petición, valida y responde JSON
service.go   reglas de negocio y transacciones
repo.go      acceso a datos con el código generado por sqlc
model.go     structs del módulo
```

- Los tipos son `structs` dentro del paquete de cada módulo. No hay una carpeta global de tipos.
- PostgreSQL con `sqlc` (SQL escrito a mano → código Go tipado) y migraciones versionadas en `db/migrations`.
- Docker Compose para la base en desarrollo (imagen `pgvector/pgvector`, que trae `pgvector`; `pg_trgm` viene en contrib).
- **Worker de alertas**: una goroutine con `time.Ticker` revisa productos bajo el stock mínimo y genera alertas.
- **Avisos en tiempo real**: un hub de WebSockets (goroutines y channels, un grupo de conexiones por `org_id`). Cuando un movimiento se confirma, el hub avisa a los clientes de esa organización. Librería: `coder/websocket` o `gorilla/websocket`.

### Frontend (web/)

- React + Vite + TanStack Query.
- **PWA instalable** con acceso a la cámara para leer QR. Funciona también en terminales industriales con navegador.
- Al recibir un aviso por WebSocket, el front invalida la caché de TanStack Query del producto o de la lista afectada y vuelve a pedir los datos.
- Modo offline (cola de movimientos que se sincroniza después) queda para una fase posterior. La clave de idempotencia ya prepara el terreno.

### Servicios externos al monolito (futuro)

- **minivec**: base de datos vectorial propia en Go (repositorio aparte), consumida por Trazo como microservicio de búsqueda vía gRPC.
- **OCR**: segundo candidato a separarse como servicio, por ser pesado y opcional.
- **Embeddings**: con un modelo local gratuito (por ejemplo `multilingual-e5-small` con Ollama) en lugar de una API paga. Los vectores se guardan en `pgvector` dentro de la misma Postgres mientras minivec no esté listo.

## 9. API

REST con JSON. Borrador de rutas para v1:

| Método | Ruta | Uso |
|--------|------|-----|
| `GET` | `/health` | Estado del servidor |
| `POST` | `/auth/registro` | Crear empresa, primera sede y admin (deja la sesión iniciada) |
| `POST` | `/auth/login` | Inicio de sesión |
| `POST` | `/auth/logout` | Cierre de sesión |
| `GET` | `/me` | Usuario, organización y sede de la sesión |
| `GET` | `/usuarios` | Usuarios de la organización (admin) |
| `POST` | `/usuarios` | Crear usuario con rol y sede (admin) |
| `POST` | `/usuarios/{id}/desactivar` | Desactivar usuario y cerrar sus sesiones (admin) |
| `POST` | `/auth/carnet` | Identificación por carnet en kiosco |
| `GET` | `/sedes` | Sedes de la organización |
| `GET` | `/categorias` | Categorías y sus esquemas |
| `POST` | `/categorias` | Crear categoría |
| `GET` | `/productos?q=` | Listar y buscar productos |
| `GET` | `/productos/{id}` | Detalle con existencias por sede |
| `POST` | `/productos` | Crear producto (valida atributos contra el esquema) |
| `GET` | `/productos/codigo/{codigo}` | Buscar por SKU, código de barras o QR |
| `POST` | `/movimientos` | Registrar entrada, salida o ajuste |
| `POST` | `/transferencias` | Transferir entre sedes |
| `GET` | `/movimientos?producto=&sede=` | Historial |
| `POST` | `/conteos` | Registrar conteo físico |
| `GET` | `/alertas` | Productos bajo el mínimo |
| `GET` | `/etiquetas?productos=` | PDF de etiquetas |
| `GET` | `/ws` | WebSocket de avisos |

Cuerpo de `POST /movimientos`:

```jsonc
{
  "producto_id": "…",
  "sede_id": "…",
  "tipo": "salida",
  "cantidad": 2,
  "nota": "cambio de rodamiento",
  "clave_idempotencia": "a3f1c2e0-…"
}
```

gRPC solo se usa para hablar con minivec, no para el cliente web.

## 10. Formas de registro

| Forma | Dónde sirve | Cómo funciona |
|-------|-------------|---------------|
| QR con celular | Oficinas, bodegas pequeñas | La cámara abre la URL del producto; el formulario ya trae el producto y la sede del usuario |
| Kiosco con lector USB | Zonas sin celulares | El lector escribe el código como teclado; Enter pasa al campo de cantidad; Enter guarda |
| Carnet + producto + cantidad | Kiosco compartido | Primero el carnet identifica al usuario, luego producto y cantidad |

Requisitos del flujo de kiosco:

- Funciona solo con lector y teclado numérico.
- Campo de foco automático, sin clics.
- Confirmación visible y sonora al guardar.
- Sesión del carnet que se cierra sola tras unos segundos sin actividad.

## 11. Búsqueda

- **v1, `pg_trgm`**: tolera errores de escritura y coincidencias parciales en nombre, SKU y referencias. "gualla 2020" encuentra "guaya 2020"; "202089" encuentra la referencia que lo contiene.
- Al crear un producto se buscan parecidos para **evitar duplicados** antes de guardar.
- **Después, búsqueda híbrida**: `pg_trgm` para texto y referencias + embeddings (`pgvector`) para significado ("cinta para enmascarar" ≈ "cinta de papel"). Se combinan los puntajes.
- **v2**: búsqueda por foto con embeddings de imagen.

## 12. Etiquetas

- Trazo genera por producto: **QR** (con la URL del producto) + **Code 128** (SKU) + texto legible.
- Se generan en Go con `skip2/go-qrcode` y `boombuler/barcode`, y se arma un PDF para hojas adhesivas tamaño carta.
- Si el producto ya trae código de barras del fabricante, se reutiliza.
- Se reimprimen solo las etiquetas nuevas o dañadas.
- Para zonas sucias (mantenimiento), etiquetas plastificadas.
- Después: salida en ZPL para impresoras de etiquetas.

## 13. Plan de avance

1. Migración inicial (tablas de la sección 6) y Docker Compose funcionando.
2. Consultas de `productos` con sqlc.
3. Productos de punta a punta: crear, listar, buscar, detalle (API + pantalla).
4. Movimientos con transacción e idempotencia.
5. Sedes, usuarios y permisos por sede.
6. Registro por QR y kiosco.
7. Alertas de stock mínimo y WebSocket.
8. Etiquetas en PDF.
9. Conteos físicos y reporte de diferencias.

Cada paso se divide en issues pequeños en GitHub, con una definición clara de "terminado".

## 14. Decisiones

| Decisión | Por qué |
|----------|---------|
| Go + React en monorepo | Más lento que Next.js solo, pero se elige para aprender Go a fondo y mejorar en React |
| `net/http` estándar primero | Entender el nivel bajo antes de usar un router; `chi` si hace falta |
| Monolito modular | Un solo despliegue y transacciones simples; los módulos quedan listos para separarse si algún día se necesita |
| Movimientos como fuente de verdad | El stock siempre se puede reconstruir y explicar desde el historial |
| Existencias por producto + sede | Una organización con varias sedes necesita saber qué hay en cada una; el catálogo es uno solo |
| Atributos en `jsonb` con esquema por categoría | Cada tipo de producto pide campos distintos sin crear una tabla por tipo |
| Clave de idempotencia por movimiento | Un reintento por mala señal no puede descontar dos veces |
| Transferencia como salida + entrada en una transacción | Nunca queda stock "perdido" entre sedes |
| `pg_trgm` antes que embeddings | Resuelve typos y referencias sin costo ni servicios extra |
| Embeddings con modelo local | Evita pagar una API por cada búsqueda |
| REST + WebSockets | REST es simple para CRUD; WebSockets avisa cambios de stock al instante |
| gRPC solo hacia minivec | Comunicación entre servicios propios; el navegador sigue con REST |
| PWA en lugar de app nativa | Una sola base de código; funciona en celulares, tablets y terminales industriales |
| QR con URL, sin Bluetooth | La cámara abre la URL directo; Bluetooth no funciona en todos los navegadores |
| Tres formas de registro | El diferenciador: registrar tiene que ser más fácil que no hacerlo |
| Medidas desde los atributos, no desde el 3D | Las medidas de un escaneo no son confiables; las ingresadas sí |
| El operario confirma lo que lee el OCR | El OCR se equivoca; un dato malo en inventario sale caro |
| IMS, no WMS | Mantener el alcance enfocado en trazabilidad de consumibles |
| Migraciones con `goose` | Un solo archivo por migración con su Up y su Down; sqlc lo lee directo y se puede correr con `go run` sin instalar nada |
| Llaves foráneas compuestas con `org_id` | La base impide mezclar datos de dos organizaciones aunque el código tenga un error |
| Correo único en todo Trazo | El login es solo correo + contraseña, sin "código de empresa". Una persona en dos empresas usa dos correos |
| Contraseñas con bcrypt (costo 12) | Hash lento con sal incluida; en la base nunca queda la contraseña |
| Sesiones en el servidor, no JWT | Logout y desactivar un usuario cortan el acceso al instante. En la base va solo el hash SHA-256 del token |
| Cookie HttpOnly, Secure, SameSite=Lax | El JavaScript no puede leer el token y otros sitios no pueden mandar POST con la sesión |
| Mismo error para correo inexistente y contraseña mala | No se puede averiguar qué correos tienen cuenta |
| Límite de 5 logins fallidos por correo cada 15 min | Frena a quien prueba contraseñas. Vive en memoria; con varios servidores pasa a Postgres o Redis |
| Header `X-Org-ID` solo con `TRAZO_MODO_DEV=true` | Sirve para desarrollar sin login y no deja un hueco en producción |
| Usuarios se desactivan, no se borran | Sus movimientos siguen apuntando a ellos y el historial queda completo |

## 15. Pendientes e ideas por mejorar

- Dominio: `trazo.app` o `trazo.io` (por verificar).
- Modelo de cobro: por sede, por usuario o por número de productos.
- Roles más finos (por ejemplo, supervisor que aprueba ajustes).
- Estado "en tránsito" en transferencias.
- Modo offline con cola de movimientos.
- Validación con usuarios reales antes de terminar v2.
- Decidir si se permite stock negativo o se bloquea siempre.
- Reportes de consumo por sede, por usuario y por periodo.
- Sugerencia de compra según el consumo promedio.
