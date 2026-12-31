import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { buscarPorCodigo, formatoNumero, LIMITE_POR_PAGINA, useProductos } from './api'
import { Cargando, ErrorConReintento, mensajeDe } from '../../components/Estado'
import { esError } from '../../lib/api'
import { useDebounce } from '../../lib/useDebounce'

export function ProductosPage() {
  const navigate = useNavigate()

  // La búsqueda y la página viven en la URL (/productos?q=tornillo&pagina=2).
  // Así se puede recargar, compartir el enlace o volver atrás sin perderlas.
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const pagina = Math.max(1, Number(params.get('pagina')) || 1)

  // Lo que hay escrito en el buscador. Se pasa a la URL con un pequeño retraso.
  const [texto, setTexto] = useState(q)
  const textoRetrasado = useDebounce(texto.trim(), 300)
  const [aviso, setAviso] = useState('')

  useEffect(() => {
    if (textoRetrasado !== q) {
      // replace: no llenar el historial con una entrada por cada búsqueda.
      setParams(textoRetrasado ? { q: textoRetrasado } : {}, { replace: true })
    }
    // Solo depende de lo escrito: q se lee tal como está en este render.
  }, [textoRetrasado])

  const consulta = useProductos(q, pagina)

  // Enter en el buscador: si lo escrito es exactamente un SKU o código de
  // barras, abre ese producto. Es lo que pasa con un lector de código, que
  // "escribe" el código y presiona Enter solo.
  async function alPresionarEnter(e: FormEvent) {
    e.preventDefault()
    const codigo = texto.trim()
    if (!codigo) return
    setAviso('')
    try {
      const producto = await buscarPorCodigo(codigo)
      navigate(`/productos/${producto.id}`)
    } catch (error) {
      if (esError(error, 404)) {
        setAviso(`Ningún producto tiene el código exacto «${codigo}». Abajo ves los más parecidos.`)
        setParams({ q: codigo }, { replace: true }) // buscar ya, sin esperar el retraso
      } else {
        setAviso(mensajeDe(error))
      }
    }
  }

  function irAPagina(n: number) {
    setParams(q ? { q, pagina: String(n) } : { pagina: String(n) })
  }

  const productos = consulta.data?.productos ?? []
  // La API no dice cuántos hay en total. Si llegó una página llena,
  // probablemente hay otra; si llegó incompleta, es la última.
  const haySiguiente = productos.length === LIMITE_POR_PAGINA

  return (
    <>
      <header className="encabezado">
        <h1>Productos</h1>
        <Link to="/productos/nuevo" className="boton boton--principal">
          Nuevo producto
        </Link>
      </header>

      <form onSubmit={alPresionarEnter} className="buscador" role="search">
        <label htmlFor="buscar" className="oculto">
          Buscar productos
        </label>
        <input
          id="buscar"
          type="search"
          autoFocus
          autoComplete="off"
          placeholder="Busca por nombre o SKU, o escanea un código y presiona Enter"
          value={texto}
          onChange={(e) => {
            setTexto(e.target.value)
            setAviso('')
          }}
        />
        {consulta.isFetching && !consulta.isPending && <span className="spinner" aria-label="Buscando" />}
      </form>

      {aviso && (
        <p className="aviso" role="status">
          {aviso}
        </p>
      )}

      {consulta.isPending ? (
        <Cargando texto="Cargando productos…" />
      ) : consulta.isError ? (
        <ErrorConReintento error={consulta.error} onReintentar={() => consulta.refetch()} />
      ) : productos.length === 0 ? (
        <SinResultados q={q} pagina={pagina} />
      ) : (
        <>
          <div className="tarjeta tarjeta--tabla">
            <table className="tabla">
              <thead>
                <tr>
                  <th>SKU</th>
                  <th>Nombre</th>
                  <th>Unidad</th>
                  <th className="num">Stock mínimo</th>
                  <th className="ocultar-movil">Proveedor</th>
                </tr>
              </thead>
              <tbody>
                {productos.map((p) => (
                  // key ayuda a React a saber qué fila es cuál entre renders.
                  <tr key={p.id} onClick={() => navigate(`/productos/${p.id}`)} className="fila-enlace">
                    <td className="mono">{p.sku}</td>
                    <td>
                      <Link to={`/productos/${p.id}`} onClick={(e) => e.stopPropagation()}>
                        {p.nombre}
                      </Link>
                    </td>
                    <td>{p.unidad}</td>
                    <td className="num">{formatoNumero(p.stock_minimo)}</td>
                    <td className="ocultar-movil">{p.proveedor ?? '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <nav className="paginacion" aria-label="Páginas">
            <button type="button" className="boton" disabled={pagina <= 1} onClick={() => irAPagina(pagina - 1)}>
              Anterior
            </button>
            <span>Página {pagina}</span>
            <button type="button" className="boton" disabled={!haySiguiente} onClick={() => irAPagina(pagina + 1)}>
              Siguiente
            </button>
          </nav>
        </>
      )}
    </>
  )
}

function SinResultados({ q, pagina }: { q: string; pagina: number }) {
  if (q) {
    return <p className="estado">No encontramos productos parecidos a «{q}».</p>
  }
  if (pagina > 1) {
    return <p className="estado">No hay más productos.</p>
  }
  return (
    <div className="estado">
      <p>Aún no hay productos en tu inventario.</p>
      <Link to="/productos/nuevo" className="boton boton--principal">
        Crear el primero
      </Link>
    </div>
  )
}
