import { useState, type ChangeEvent, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import {
  useActualizarProducto,
  useCrearProducto,
  useProducto,
  type DatosProducto,
  type Producto,
} from './api'
import { Campo } from '../../components/Campo'
import { Cargando, ErrorConReintento, mensajeDe } from '../../components/Estado'
import { ApiError, esError } from '../../lib/api'

// La misma pantalla sirve para crear (/productos/nuevo) y editar
// (/productos/:id/editar). Si la ruta trae :id, es edición.
export function ProductoFormPage() {
  const { id } = useParams()
  return id ? <EditarProducto id={id} /> : <ProductoForm />
}

// EditarProducto primero carga el producto y luego pinta el formulario lleno.
function EditarProducto({ id }: { id: string }) {
  const consulta = useProducto(id)

  if (consulta.isPending) return <Cargando texto="Cargando producto…" />
  if (consulta.isError) {
    if (esError(consulta.error, 404)) {
      return <p className="estado">Ese producto no existe.</p>
    }
    return <ErrorConReintento error={consulta.error} onReintentar={() => consulta.refetch()} />
  }
  return <ProductoForm producto={consulta.data} />
}

// Los inputs siempre manejan texto, aunque el campo sea un número. Por eso el
// formulario tiene su propio tipo y se convierte a DatosProducto al enviar.
type Valores = {
  sku: string
  nombre: string
  unidad: string
  stock_minimo: string
  proveedor: string
  codigo_barras: string
}

type Errores = Partial<Record<keyof Valores, string>>

const UNIDADES = ['und', 'caja', 'paquete', 'rollo', 'litro', 'galón', 'kg', 'metro', 'resma']

function ProductoForm({ producto }: { producto?: Producto }) {
  const navigate = useNavigate()
  const crear = useCrearProducto()
  const actualizar = useActualizarProducto(producto?.id ?? '')
  const mutacion = producto ? actualizar : crear

  const [valores, setValores] = useState<Valores>({
    sku: producto?.sku ?? '',
    nombre: producto?.nombre ?? '',
    unidad: producto?.unidad ?? 'und',
    stock_minimo: String(producto?.stock_minimo ?? 0),
    proveedor: producto?.proveedor ?? '',
    codigo_barras: producto?.codigo_barras ?? '',
  })
  const [errores, setErrores] = useState<Errores>({})
  const [errorGeneral, setErrorGeneral] = useState('')

  function cambiar(campo: keyof Valores) {
    return (e: ChangeEvent<HTMLInputElement>) => setValores({ ...valores, [campo]: e.target.value })
  }

  function enviar(e: FormEvent) {
    e.preventDefault()
    setErrorGeneral('')

    const nuevos = validar(valores)
    setErrores(nuevos)
    if (Object.keys(nuevos).length > 0) return

    const datos: DatosProducto = {
      // Todavía no hay pantalla de categorías: al editar se conservan la
      // categoría y los atributos que ya tenía el producto.
      categoria_id: producto?.categoria_id ?? null,
      atributos: producto?.atributos ?? {},
      sku: valores.sku.trim(),
      nombre: valores.nombre.trim(),
      unidad: valores.unidad.trim(),
      stock_minimo: Number(valores.stock_minimo),
      // Un texto vacío se manda como null ("no tiene proveedor").
      proveedor: valores.proveedor.trim() || null,
      codigo_barras: valores.codigo_barras.trim() || null,
    }

    mutacion.mutate(datos, {
      onSuccess: (guardado) => navigate(`/productos/${guardado.id}`),
      onError: (error) => {
        const { porCampo, general } = erroresDeLaApi(error)
        setErrores(porCampo)
        setErrorGeneral(general)
      },
    })
  }

  const titulo = producto ? `Editar ${producto.nombre}` : 'Nuevo producto'
  const volverA = producto ? `/productos/${producto.id}` : '/productos'

  return (
    <>
      <Link to={volverA} className="volver">
        ← Volver
      </Link>
      <header className="encabezado">
        <h1>{titulo}</h1>
      </header>

      <form onSubmit={enviar} noValidate className="tarjeta formulario">
        <div className="formulario__fila">
          <Campo
            etiqueta="SKU"
            autoFocus
            ayuda="Tu código interno. No se puede repetir."
            value={valores.sku}
            onChange={cambiar('sku')}
            error={errores.sku}
          />
          <Campo
            etiqueta="Código de barras"
            ayuda="Opcional. Puedes escanearlo aquí."
            value={valores.codigo_barras}
            onChange={cambiar('codigo_barras')}
            error={errores.codigo_barras}
            // Un lector presiona Enter al final; aquí no queremos que eso
            // envíe el formulario a medio llenar.
            onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
          />
        </div>

        <Campo etiqueta="Nombre" value={valores.nombre} onChange={cambiar('nombre')} error={errores.nombre} />

        <div className="formulario__fila">
          <Campo
            etiqueta="Unidad"
            list="unidades"
            value={valores.unidad}
            onChange={cambiar('unidad')}
            error={errores.unidad}
          />
          {/* datalist da sugerencias pero deja escribir cualquier unidad. */}
          <datalist id="unidades">
            {UNIDADES.map((u) => (
              <option key={u} value={u} />
            ))}
          </datalist>
          <Campo
            etiqueta="Stock mínimo"
            type="number"
            min={0}
            step="any"
            inputMode="decimal"
            ayuda="Por debajo de esta cantidad se marca en ámbar."
            value={valores.stock_minimo}
            onChange={cambiar('stock_minimo')}
            error={errores.stock_minimo}
          />
        </div>

        <Campo etiqueta="Proveedor" ayuda="Opcional." value={valores.proveedor} onChange={cambiar('proveedor')} error={errores.proveedor} />

        {errorGeneral && (
          <p className="aviso aviso--error" role="alert">
            {errorGeneral}
          </p>
        )}

        <div className="formulario__acciones">
          <Link to={volverA} className="boton">
            Cancelar
          </Link>
          <button type="submit" className="boton boton--principal" disabled={mutacion.isPending}>
            {mutacion.isPending ? 'Guardando…' : producto ? 'Guardar cambios' : 'Crear producto'}
          </button>
        </div>
      </form>
    </>
  )
}

function validar(v: Valores): Errores {
  const errores: Errores = {}
  if (!v.sku.trim()) errores.sku = 'Escribe el SKU'
  if (!v.nombre.trim()) errores.nombre = 'Escribe el nombre'
  if (!v.unidad.trim()) errores.unidad = 'Escribe la unidad (und, caja, litro…)'
  const minimo = Number(v.stock_minimo)
  if (v.stock_minimo.trim() === '' || Number.isNaN(minimo)) errores.stock_minimo = 'Escribe un número'
  else if (minimo < 0) errores.stock_minimo = 'No puede ser negativo'
  return errores
}

// erroresDeLaApi reparte un error de la API entre los campos del formulario
// y un mensaje general para lo que no encaja en ningún campo.
function erroresDeLaApi(error: Error): { porCampo: Errores; general: string } {
  if (!(error instanceof ApiError)) return { porCampo: {}, general: mensajeDe(error) }

  switch (error.codigo) {
    case 'sku_repetido': // 409
      return { porCampo: { sku: error.message }, general: '' }
    case 'codigo_barras_repetido': // 409
      return { porCampo: { codigo_barras: error.message }, general: '' }
    case 'datos_invalidos': {
      // detalles = { "sku": "es obligatorio", "atributos.diametro_mm": "..." }
      const porCampo: Errores = {}
      const otros: string[] = []
      for (const [campo, problema] of Object.entries(error.detalles)) {
        if (campo in camposDelFormulario) porCampo[campo as keyof Valores] = problema
        else otros.push(`${campo}: ${problema}`)
      }
      return { porCampo, general: otros.join('. ') }
    }
    default:
      return { porCampo: {}, general: error.message }
  }
}

const camposDelFormulario: Record<keyof Valores, true> = {
  sku: true,
  nombre: true,
  unidad: true,
  stock_minimo: true,
  proveedor: true,
  codigo_barras: true,
}
