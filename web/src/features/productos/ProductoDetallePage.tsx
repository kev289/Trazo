import { Link, useParams } from 'react-router'
import { estadoStock, formatoNumero, useProducto, type EstadoStock } from './api'
import { Cargando, ErrorConReintento } from '../../components/Estado'
import { esError } from '../../lib/api'

const textoEstado: Record<EstadoStock, string> = {
  agotado: 'Agotado',
  bajo: 'Bajo el mínimo',
  ok: 'OK',
}

export function ProductoDetallePage() {
  // useParams lee el :id de la ruta /productos/:id
  const { id = '' } = useParams()
  const consulta = useProducto(id)

  if (consulta.isPending) return <Cargando texto="Cargando producto…" />
  if (consulta.isError) {
    if (esError(consulta.error, 404)) {
      return (
        <div className="estado">
          <p>Ese producto no existe o es de otra empresa.</p>
          <Link to="/productos">Volver a productos</Link>
        </div>
      )
    }
    return <ErrorConReintento error={consulta.error} onReintentar={() => consulta.refetch()} />
  }

  const p = consulta.data
  const total = p.existencias.reduce((suma, e) => suma + e.cantidad, 0)
  const atributos = Object.entries(p.atributos)

  // Peor estado entre todas las sedes, para el aviso de arriba.
  const estados = p.existencias.map((e) => estadoStock(e.cantidad, p.stock_minimo))
  const alerta = estados.includes('agotado') ? 'agotado' : estados.includes('bajo') ? 'bajo' : null

  return (
    <>
      <Link to="/productos" className="volver">
        ← Productos
      </Link>

      <header className="encabezado">
        <div>
          <p className="mono texto-suave">{p.sku}</p>
          <h1>{p.nombre}</h1>
        </div>
        <Link to={`/productos/${p.id}/editar`} className="boton">
          Editar
        </Link>
      </header>

      {alerta && (
        <p className={`aviso aviso--${alerta === 'agotado' ? 'error' : 'alerta'}`} role="status">
          {alerta === 'agotado'
            ? 'Este producto está agotado en al menos una sede.'
            : 'Este producto está por debajo del stock mínimo en al menos una sede.'}
        </p>
      )}

      <div className="rejilla">
        <section className="tarjeta">
          <h2>Datos</h2>
          <dl className="datos">
            <dt>Unidad</dt>
            <dd>{p.unidad}</dd>
            <dt>Stock mínimo</dt>
            <dd>{formatoNumero(p.stock_minimo)}</dd>
            <dt>Proveedor</dt>
            <dd>{p.proveedor ?? '—'}</dd>
            <dt>Código de barras</dt>
            <dd className="mono">{p.codigo_barras ?? '—'}</dd>
            {atributos.map(([clave, valor]) => (
              <Fila key={clave} clave={clave} valor={String(valor)} />
            ))}
          </dl>
        </section>

        <section className="tarjeta tarjeta--tabla">
          <h2>Stock por sede</h2>
          {p.existencias.length === 0 ? (
            <p className="estado">Todavía no hay existencias. Aparecerán cuando se registren movimientos.</p>
          ) : (
            <table className="tabla">
              <thead>
                <tr>
                  <th>Sede</th>
                  <th className="ocultar-movil">Ubicación</th>
                  <th className="num">Cantidad</th>
                  <th>Estado</th>
                </tr>
              </thead>
              <tbody>
                {p.existencias.map((e) => {
                  const estado = estadoStock(e.cantidad, p.stock_minimo)
                  return (
                    <tr key={e.sede_id}>
                      <td>{e.sede_nombre}</td>
                      <td className="ocultar-movil">{e.ubicacion ?? '—'}</td>
                      <td className="num">
                        {formatoNumero(e.cantidad)} {p.unidad}
                      </td>
                      <td>
                        <span className={`insignia insignia--${estado}`}>{textoEstado[estado]}</span>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
              <tfoot>
                <tr>
                  <td>Total</td>
                  <td className="ocultar-movil" />
                  <td className="num">
                    {formatoNumero(total)} {p.unidad}
                  </td>
                  <td />
                </tr>
              </tfoot>
            </table>
          )}
        </section>
      </div>
    </>
  )
}

// Fila devuelve <dt> y <dd> juntos dentro de un Fragment (<>...</>), sin un
// div de por medio, porque un div dentro de <dl> rompería la lista.
function Fila({ clave, valor }: { clave: string; valor: string }) {
  return (
    <>
      <dt>{clave.replaceAll('_', ' ')}</dt>
      <dd>{valor}</dd>
    </>
  )
}
