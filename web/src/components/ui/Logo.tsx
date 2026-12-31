import { useEffect, useId, useRef, useState } from 'react'
import { cx } from '@/lib/ui'

// Trazo's logo drawn in the JSX itself (not as an <img>) so its parts can be
// animated: the "t" with a teal shelf under it (2 posts + 2 shelves).
//
// Intro animation: the posts rise and the shelves arrive wavy and straighten
// out (the messy thing that ends up in order). It plays only once per browser
// session, and never if the person asked for reduced motion.
//
// The colors are tokens, so they follow the theme: the square of the icon takes
// the text color and its "t" the background one (black and white in light mode,
// the other way round in dark mode). The shelf is teal in both.

// The five letters of "trazo" (Space Grotesk Bold converted to outlines).
const LETTERS = [
  { transform: "translate(0 60.91) scale(0.072 -0.072)", d: "M260 0Q211 0 180.5 30.5Q150 61 150 112V392H26V496H150V650H276V496H412V392H276V134Q276 104 304 104H400V0Z" },
  { transform: "translate(30.83 60.91) scale(0.072 -0.072)", d: "M70 0V496H194V440H212Q223 470 248.5 484.0Q274 498 308 498H368V386H306Q258 386 227.0 360.5Q196 335 196 282V0Z" },
  { transform: "translate(57.34 60.91) scale(0.072 -0.072)", d: "M224 -14Q171 -14 129.0 4.5Q87 23 62.5 58.5Q38 94 38 145Q38 196 62.5 230.5Q87 265 130.5 282.5Q174 300 230 300H366V328Q366 363 344.0 385.5Q322 408 274 408Q227 408 204.0 386.5Q181 365 174 331L58 370Q70 408 96.5 439.5Q123 471 167.5 490.5Q212 510 276 510Q374 510 431.0 461.0Q488 412 488 319V134Q488 104 516 104H556V0H472Q435 0 411.0 18.0Q387 36 387 66V67H368Q364 55 350.0 35.5Q336 16 306.0 1.0Q276 -14 224 -14ZM246 88Q299 88 332.5 117.5Q366 147 366 196V206H239Q204 206 184.0 191.0Q164 176 164 149Q164 122 185.0 105.0Q206 88 246 88Z" },
  { transform: "translate(96.96 60.91) scale(0.072 -0.072)", d: "M52 0V150L324 376V392H62V496H462V346L190 120V104H470V0Z" },
  { transform: "translate(132.26 60.91) scale(0.072 -0.072)", d: "M306 -14Q232 -14 173.0 16.0Q114 46 80.0 103.0Q46 160 46 240V256Q46 336 80.0 393.0Q114 450 173.0 480.0Q232 510 306 510Q380 510 439.0 480.0Q498 450 532.0 393.0Q566 336 566 256V240Q566 160 532.0 103.0Q498 46 439.0 16.0Q380 -14 306 -14ZM306 98Q364 98 402.0 135.5Q440 173 440 243V253Q440 323 402.5 360.5Q365 398 306 398Q248 398 210.0 360.5Q172 323 172 253V243Q172 173 210.0 135.5Q248 98 306 98Z" },
]

// The "t" alone, for the square icon.
const T = {
  transform: 'translate(36.42 60.8) scale(0.062 -0.062)',
  d: 'M260 0Q211 0 180.5 30.5Q150 61 150 112V392H26V496H150V650H276V496H412V392H276V134Q276 104 304 104H400V0Z',
}

// Shelf measurements in each version (in viewBox units).
type Measures = { x1: number; x2: number; top: number; bottom: number; shelves: [number, number]; stroke: number }
const FULL: Measures = { x1: 1.6, x2: 30, top: 65.5, bottom: 80, shelves: [69.5, 76.5], stroke: 3.2 }
const ICON: Measures = { x1: 33, x2: 67, top: 66, bottom: 83, shelves: [70, 78.5], stroke: 4.2 }

// shelf builds the line of one shelf as two curves. With wave = 0 it is
// straight; with wave > 0 it is wavy. Both versions have the same commands, so
// the browser can go smoothly from one to the other.
function shelf(x1: number, x2: number, y: number, wave: number) {
  const mid = (x1 + x2) / 2
  const q = (x2 - x1) / 6
  return `M${x1} ${y}C${x1 + q} ${y - wave} ${mid - q} ${y + wave} ${mid} ${y}C${mid + q} ${y - wave} ${x2 - q} ${y + wave} ${x2} ${y}`
}

const SESSION_KEY = 'trazo.logo-animated'

// useAnimateOnce says whether this logo should animate: only the first one
// drawn in the session, and only if reduced motion was not requested.
function useAnimateOnce() {
  // The initial value only reads; the mark is written in the effect, because
  // in development StrictMode calls this function twice.
  const [animate] = useState(() => {
    try {
      if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return false
      return !sessionStorage.getItem(SESSION_KEY)
    } catch {
      return false // without sessionStorage (strict private mode): no animation
    }
  })

  useEffect(() => {
    try {
      sessionStorage.setItem(SESSION_KEY, '1')
    } catch {
      // without sessionStorage there is nothing to remember
    }
  }, [])

  return animate
}

// The posts grow from their own bottom edge.
const post = 'origin-bottom [transform-box:fill-box]'

type Props = {
  variant: 'full' | 'icon'
  className?: string
  title?: string
}

export function Logo({ variant, className, title = 'Trazo' }: Props) {
  const animate = useAnimateOnce()
  const m = variant === 'full' ? FULL : ICON
  // A unique id (without ":") so the second shelf's animation can say "start
  // 0.15 s after the first one".
  const id = 'e' + useId().replace(/[^a-zA-Z0-9]/g, '')
  const first = useRef<SVGAnimateElement>(null)

  useEffect(() => {
    if (!animate) return
    // begin="indefinite": the shelves wait for us to start them. They go once
    // the posts are already rising (the rise is CSS, animate-rise in styles.css).
    const t = setTimeout(() => first.current?.beginElement?.(), 200)
    return () => clearTimeout(t)
  }, [animate])

  const wave = variant === 'full' ? 3 : 4

  return (
    <svg
      viewBox={variant === 'full' ? '-16 -16 208.3 113.2' : '0 0 100 100'}
      className={className}
      role="img"
      aria-label={title}
    >
      {variant === 'icon' && <rect x="0.5" y="0.5" width="99" height="99" rx="22" className="fill-fg" />}

      <g className={variant === 'icon' ? 'fill-bg' : 'fill-current'}>
        {(variant === 'full' ? LETTERS : [T]).map((letter) => (
          <path key={letter.transform} transform={letter.transform} d={letter.d} />
        ))}
      </g>

      <g fill="none" className="stroke-accent" strokeWidth={m.stroke} strokeLinecap="round" strokeLinejoin="round">
        {/* The posts rise from below (animate-rise, styles.css); the shelves
            are animated just below with SVG. */}
        <path className={cx(post, animate && 'animate-rise')} d={`M${m.x1} ${m.bottom}V${m.top}`} />
        <path className={cx(post, animate && 'animate-rise')} d={`M${m.x2} ${m.bottom}V${m.top}`} />

        {m.shelves.map((y, i) => {
          const straight = shelf(m.x1, m.x2, y, 0)
          const wavy = shelf(m.x1, m.x2, y, wave)
          // When animated, the shelf starts invisible and wavy; fill="freeze"
          // leaves it straight and visible at the end. The second one goes 0.15 s later.
          const begin = i === 0 ? 'indefinite' : `${id}.begin+0.15s`
          const appear = i === 0 ? `${id}.begin` : `${id}.begin+0.15s`
          return (
            <path key={y} d={animate ? wavy : straight} opacity={animate ? 0 : 1}>
              {animate && (
                <>
                  <animate
                    ref={i === 0 ? first : undefined}
                    id={i === 0 ? id : undefined}
                    attributeName="d"
                    values={`${wavy};${shelf(m.x1, m.x2, y, -wave * 0.5)};${straight}`}
                    begin={begin}
                    dur="0.6s"
                    calcMode="spline"
                    keyTimes="0;0.5;1"
                    keySplines="0.4 0 0.2 1;0.4 0 0.2 1"
                    fill="freeze"
                  />
                  <animate
                    attributeName="opacity"
                    values="0;1"
                    begin={appear}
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
