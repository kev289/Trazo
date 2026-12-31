// Pantalla para las secciones del dock que todavía no existen.
export function Pronto({ titulo, texto }: { titulo: string; texto: string }) {
  return (
    <>
      <header className="encabezado">
        <h1>{titulo}</h1>
      </header>
      <div className="tarjeta estado">
        <p>{texto}</p>
      </div>
    </>
  )
}
