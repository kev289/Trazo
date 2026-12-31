import { useEffect, useId, useRef, useState } from 'react'

// Logo de Trazo dibujado en el propio JSX (no como <img>) para poder animar
// sus partes: la "t" con una estantería turquesa debajo (2 postes + 2 estantes).
//
// Animación de entrada: los postes suben y los estantes llegan ondulados y se
// enderezan (lo desordenado que queda en orden). Sale una sola vez por sesión
// del navegador y nunca si la persona pidió reducir el movimiento.

// Las cinco letras de "trazo" (Space Grotesk Bold convertida a trazos).
const LETRAS = [
  { transform: "translate(0 60.91) scale(0.072 -0.072)", d: "M260 0Q211 0 180.5 30.5Q150 61 150 112V392H26V496H150V650H276V496H412V392H276V134Q276 104 304 104H400V0Z" },
  { transform: "translate(30.83 60.91) scale(0.072 -0.072)", d: "M70 0V496H194V440H212Q223 470 248.5 484.0Q274 498 308 498H368V386H306Q258 386 227.0 360.5Q196 335 196 282V0Z" },
  { transform: "translate(57.34 60.91) scale(0.072 -0.072)", d: "M224 -14Q171 -14 129.0 4.5Q87 23 62.5 58.5Q38 94 38 145Q38 196 62.5 230.5Q87 265 130.5 282.5Q174 300 230 300H366V328Q366 363 344.0 385.5Q322 408 274 408Q227 408 204.0 386.5Q181 365 174 331L58 370Q70 408 96.5 439.5Q123 471 167.5 490.5Q212 510 276 510Q374 510 431.0 461.0Q488 412 488 319V134Q488 104 516 104H556V0H472Q435 0 411.0 18.0Q387 36 387 66V67H368Q364 55 350.0 35.5Q336 16 306.0 1.0Q276 -14 224 -14ZM246 88Q299 88 332.5 117.5Q366 147 366 196V206H239Q204 206 184.0 191.0Q164 176 164 149Q164 122 185.0 105.0Q206 88 246 88Z" },
  { transform: "translate(96.96 60.91) scale(0.072 -0.072)", d: "M52 0V150L324 376V392H62V496H462V346L190 120V104H470V0Z" },
  { transform: "translate(132.26 60.91) scale(0.072 -0.072)", d: "M306 -14Q232 -14 173.0 16.0Q114 46 80.0 103.0Q46 160 46 240V256Q46 336 80.0 393.0Q114 450 173.0 480.0Q232 510 306 510Q380 510 439.0 480.0Q498 450 532.0 393.0Q566 336 566 256V240Q566 160 532.0 103.0Q498 46 439.0 16.0Q380 -14 306 -14ZM306 98Q364 98 402.0 135.5Q440 173 440 243V253Q440 323 402.5 360.5Q365 398 306 398Q248 398 210.0 360.5Q172 323 172 253V243Q172 173 210.0 135.5Q248 98 306 98Z" },
]

// La "t" sola, para el ícono cuadrado.
const T = {
  transform: 'translate(36.42 60.8) scale(0.062 -0.062)',
  d: 'M260 0Q211 0 180.5 30.5Q150 61 150 112V392H26V496H150V650H276V496H412V392H276V134Q276 104 304 104H400V0Z',
}

// Medidas de la estantería en cada versión (en unidades del viewBox).
type Medidas = { x1: number; x2: number; arriba: number; abajo: number; estantes: [number, number]; grosor: number }
const COMPLETO: Medidas = { x1: 1.6, x2: 30, arriba: 65.5, abajo: 80, estantes: [69.5, 76.5], grosor: 3.2 }
const ICONO: Medidas = { x1: 33, x2: 67, arriba: 66, abajo: 83, estantes: [70, 78.5], grosor: 4.2 }

// estante arma la línea de un estante como dos curvas. Con ola = 0 es recta;
// con ola > 0 es ondulada. Las dos versiones tienen los mismos comandos, así
// el navegador puede pasar de una a otra suavemente.
function estante(x1: number, x2: number, y: number, ola: number) {
  const medio = (x1 + x2) / 2
  const q = (x2 - x1) / 6
  return `M${x1} ${y}C${x1 + q} ${y - ola} ${medio - q} ${y + ola} ${medio} ${y}C${medio + q} ${y - ola} ${x2 - q} ${y + ola} ${x2} ${y}`
}

const CLAVE_SESION = 'trazo.logo-animado'

// useAnimarUnaVez dice si este logo debe animarse: solo el primero que se
// pinta en la sesión, y solo si no se pidió reducir el movimiento.
function useAnimarUnaVez() {
  // El valor inicial solo lee; la marca se escribe en el efecto, porque en
  // desarrollo StrictMode llama dos veces a esta función.
  const [animar] = useState(() => {
    try {
      if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return false
      return !sessionStorage.getItem(CLAVE_SESION)
    } catch {
      return false // sin sessionStorage (modo privado estricto): sin animación
    }
  })

  useEffect(() => {
    try {
      sessionStorage.setItem(CLAVE_SESION, '1')
    } catch {
      // sin sessionStorage no hay nada que recordar
    }
  }, [])

  return animar
}

type Props = {
  variante: 'completo' | 'icono'
  className?: string
  titulo?: string
}

export function Logo({ variante, className, titulo = 'Trazo' }: Props) {
  const animar = useAnimarUnaVez()
  const m = variante === 'completo' ? COMPLETO : ICONO
  // Un id único (sin ":") para que la animación del segundo estante pueda
  // decir "empieza 0,15 s después que la del primero".
  const id = 'e' + useId().replace(/[^a-zA-Z0-9]/g, '')
  const primera = useRef<SVGAnimateElement>(null)

  useEffect(() => {
    if (!animar) return
    // begin="indefinite": los estantes esperan a que los lancemos. Salen
    // cuando los postes ya van subiendo (la subida es CSS, ver styles.css).
    const t = setTimeout(() => primera.current?.beginElement(), 200)
    return () => clearTimeout(t)
  }, [animar])

  const ola = variante === 'completo' ? 3 : 4

  return (
    <svg
      viewBox={variante === 'completo' ? '-16 -16 208.3 113.2' : '0 0 100 100'}
      className={[className, animar ? 'logo--entrada' : ''].filter(Boolean).join(' ')}
      role="img"
      aria-label={titulo}
    >
      {variante === 'icono' && <rect x="0.5" y="0.5" width="99" height="99" rx="22" fill="#0b0b0b" />}

      <g fill={variante === 'icono' ? '#ffffff' : 'currentColor'}>
        {(variante === 'completo' ? LETRAS : [T]).map((letra) => (
          <path key={letra.transform} transform={letra.transform} d={letra.d} />
        ))}
      </g>

      <g fill="none" stroke="#14B8A6" strokeWidth={m.grosor} strokeLinecap="round" strokeLinejoin="round">
        <path className="logo__poste" d={`M${m.x1} ${m.abajo}V${m.arriba}`} />
        <path className="logo__poste" d={`M${m.x2} ${m.abajo}V${m.arriba}`} />

        {m.estantes.map((y, i) => {
          const recta = estante(m.x1, m.x2, y, 0)
          const ondulada = estante(m.x1, m.x2, y, ola)
          // Si se anima, el estante arranca invisible y ondulado; fill="freeze"
          // lo deja recto y visible al terminar. El segundo sale 0,15 s después.
          const comienzo = i === 0 ? 'indefinite' : `${id}.begin+0.15s`
          const aparece = i === 0 ? `${id}.begin` : `${id}.begin+0.15s`
          return (
            <path key={y} d={animar ? ondulada : recta} opacity={animar ? 0 : 1}>
              {animar && (
                <>
                  <animate
                    ref={i === 0 ? primera : undefined}
                    id={i === 0 ? id : undefined}
                    attributeName="d"
                    values={`${ondulada};${estante(m.x1, m.x2, y, -ola * 0.5)};${recta}`}
                    begin={comienzo}
                    dur="0.6s"
                    calcMode="spline"
                    keyTimes="0;0.5;1"
                    keySplines="0.4 0 0.2 1;0.4 0 0.2 1"
                    fill="freeze"
                  />
                  <animate
                    attributeName="opacity"
                    values="0;1"
                    begin={aparece}
                    dur="0.15s"
                    fill="freeze"
                  />
                </>
              )}
            </path>
          )
        })}
      </g>
    </svg>
  )
}
