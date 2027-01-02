// Class recipes: the Tailwind classes of the pieces that repeat on every
// screen (buttons, fields, cards, tables, notices, badges). A screen writes
// className={ui.card} instead of the long list, so all of them look the same
// and a change here reaches the whole app. The colors and sizes are the
// tokens of styles.css (bg-surface, text-muted, h-control...).

// cx joins class names and skips the empty ones:
//   cx('a', done && 'b', undefined) -> 'a b' or 'a'
export function cx(...parts: (string | false | null | undefined)[]) {
  return parts.filter(Boolean).join(' ')
}

type ButtonVariant = 'default' | 'primary' | 'danger'
type ButtonSize = 'normal' | 'small'

const buttonBase =
  'inline-flex items-center justify-center gap-2 border rounded-md font-semibold no-underline whitespace-nowrap ' +
  'disabled:opacity-45 disabled:cursor-not-allowed [&_svg]:size-5 [&_svg]:shrink-0'

const buttonVariants: Record<ButtonVariant, string> = {
  default: 'border-line-strong bg-surface text-fg hover:bg-hover hover:text-fg',
  // The main action of a screen: one per screen, black text on teal.
  primary: 'border-accent bg-accent text-on-accent hover:bg-accent-hover hover:text-on-accent',
  danger: 'border-danger bg-danger text-on-danger hover:brightness-90 hover:text-on-danger',
}

const buttonSizes: Record<ButtonSize, string> = {
  normal: 'min-h-control px-5',
  // Inside table rows and dense lists; still 40 px tall.
  small: 'min-h-10 px-3.5 text-sm',
}

export function button(variant: ButtonVariant = 'default', size: ButtonSize = 'normal', wide = false) {
  return cx(buttonBase, buttonVariants[variant], buttonSizes[size], wide && 'w-full')
}

type NoticeKind = 'info' | 'error' | 'warning' | 'ok'

const noticeKinds: Record<NoticeKind, string> = {
  info: 'border border-line bg-surface-2',
  error: 'border border-danger bg-danger-bg text-danger',
  // Something to watch, not an error: a strong border, no color.
  warning: 'border-2 border-fg bg-surface text-fg',
  ok: 'border border-accent bg-accent-soft text-fg',
}

export function notice(kind: NoticeKind = 'info') {
  return cx('mb-4 rounded-md px-4 py-3', noticeKinds[kind])
}

type BadgeKind = 'default' | 'low' | 'out' | 'muted' | 'move-in' | 'move-out' | 'move-transfer' | 'move-adjustment'

// Below the minimum: a ring before the text. Out of stock: inverted, with a diamond.
const ring = "before:content-[''] before:size-[9px] before:flex-none before:rounded-full before:border-2 before:border-current"
const diamond =
  "before:content-[''] before:size-2 before:flex-none before:rounded-[1px] before:bg-current before:rotate-45"

const badgeKinds: Record<BadgeKind, string> = {
  default: 'border-line bg-surface text-fg',
  low: cx('border-line bg-surface text-fg', ring),
  out: cx('border-fg bg-fg text-bg', diamond),
  muted: 'border-line bg-surface-2 text-muted',
  // Movement types: teal only for what came in.
  'move-in': 'border-accent bg-accent-soft text-fg',
  'move-out': 'border-line bg-surface-2 text-fg',
  'move-transfer': 'border-line-strong bg-surface text-fg',
  'move-adjustment': 'border-dashed border-line-strong bg-surface text-fg',
}

export function badge(kind: BadgeKind = 'default') {
  return cx(
    'inline-flex items-center gap-[0.45rem] whitespace-nowrap rounded-full border px-[0.7rem] py-[0.2rem] text-xs font-semibold',
    badgeKinds[kind],
  )
}

export const ui = {
  button,
  notice,
  badge,

  iconButton:
    'grid size-control place-items-center rounded-md border border-line bg-surface p-0 text-xs font-bold text-fg hover:bg-hover [&_svg]:size-5',
  iconButtonSmall:
    'grid size-9 place-items-center rounded-sm border border-line bg-surface p-0 text-fg hover:bg-hover [&_svg]:size-4',

  // Forms.
  // A field takes its own height. It only shares the width when it sits in a
  // formRow: growing with flex-1 inside a column (the movement panel) left
  // big gaps between the fields.
  field: 'mb-4 flex flex-col gap-1.5 [&>label]:text-sm [&>label]:font-semibold',
  fieldError: 'text-sm text-danger',
  fieldHint: 'text-sm text-muted',
  form: 'max-w-[720px]',
  formRow: 'flex gap-4 max-md:flex-col max-md:gap-0 [&>*]:min-w-0 [&>*]:flex-1 max-md:[&>*]:flex-none',
  formActions: 'mt-2 flex justify-end gap-3',

  // Cards. Tables reach the card's edge and scroll if they do not fit.
  card: 'rounded-lg border border-line bg-surface p-5',
  cardTable: 'overflow-x-auto rounded-lg border border-line bg-surface [&>h2]:px-5 [&>h2]:pt-5 [&>h2]:mb-3',

  // Tables: lines between rows, the header in muted text.
  table:
    'w-full border-collapse ' +
    '[&_th]:border-b [&_th]:border-line-strong [&_th]:px-5 [&_th]:py-3.5 [&_th]:text-left [&_th]:align-middle [&_th]:text-sm [&_th]:font-semibold [&_th]:whitespace-nowrap [&_th]:text-muted ' +
    '[&_td]:border-b [&_td]:border-line [&_td]:px-5 [&_td]:py-3.5 [&_td]:text-left [&_td]:align-middle ' +
    '[&_tbody_tr:last-child_td]:border-b-0 [&_tfoot_td]:border-t [&_tfoot_td]:border-b-0 [&_tfoot_td]:border-line-strong [&_tfoot_td]:font-bold',
  // A number column: right-aligned, digits of the same width.
  numHead: '!text-right tabular-nums',
  numCell: '!text-right tabular-nums font-display font-semibold',
  rowLink: 'cursor-pointer hover:bg-hover [&_a]:text-fg [&_a]:no-underline',

  // Page frame.
  pageHeader: 'mb-7 flex flex-wrap items-end justify-between gap-4',
  pageHeaderSub: 'mt-1.5 text-lg text-muted',
  pageHeaderActions: 'flex flex-wrap gap-3',
  sectionHead:
    'flex items-baseline justify-between gap-4 border-b border-line-strong pb-3 [&>h2]:m-0 [&>h2]:text-xl [&_a]:text-sm',
  backLink: 'mb-2 inline-flex min-h-11 items-center text-sm',
  stack: 'flex flex-col gap-5',

  // States: loading, empty, error.
  state: 'flex flex-col items-center gap-3 px-4 py-10 text-center text-muted',
  stateFullscreen: 'flex min-h-screen flex-col items-center justify-center gap-3 px-4 py-10 text-center text-muted',
  spinner: 'inline-block size-5 animate-spin rounded-full border-2 border-line border-t-accent',

  // Rows separated by lines, no cards on cards (home lists).
  list: 'm-0 list-none p-0',
  listRow:
    'flex min-h-[76px] items-center justify-between gap-4 border-b border-line px-1 py-3.5 font-normal text-fg no-underline ' +
    '[&_b]:block [&_b]:font-semibold [&_small]:mt-0.5 [&_small]:block [&_small]:text-sm [&_small]:text-muted',
  listRowLink: 'hover:bg-hover hover:text-fg',
  listEmpty: 'py-6 text-muted',

  // A definition list of a product's data.
  data: 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2.5 [&_dt]:capitalize [&_dt]:text-muted [&_dd]:m-0',

  // Pill buttons where the chosen one is inverted (filters, language).
  chip:
    'min-h-11 rounded-full border border-line bg-surface px-4 text-sm font-semibold text-fg hover:bg-hover ' +
    'aria-pressed:border-fg aria-pressed:bg-fg aria-pressed:text-bg',

  // A group of radio buttons drawn as one segmented control. The real radio
  // stays (hidden) so the arrow keys and screen readers still work. The chosen
  // one is inverted; teal stays for the confirm button.
  segmented: 'mb-5 inline-flex flex-wrap overflow-hidden rounded-md border border-line-strong p-0',
  segmentedOption:
    'relative cursor-pointer [&+&>span]:border-l [&+&>span]:border-line-strong ' +
    '[&>input]:absolute [&>input]:size-px [&>input]:opacity-0 ' +
    '[&>span]:flex [&>span]:min-h-control [&>span]:items-center [&>span]:px-[1.1rem] [&>span]:font-semibold ' +
    'has-checked:[&>span]:bg-fg has-checked:[&>span]:text-bg has-focus-visible:[&>span]:shadow-[inset_0_0_0_3px_var(--accent)]',

  quantity: 'font-display font-semibold tabular-nums whitespace-nowrap',
}
