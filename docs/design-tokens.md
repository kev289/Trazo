# Design tokens (v0.2.0)

Trazo's look in one place. Every token is a CSS variable in `web/src/styles.css`, and Tailwind CSS v4 turns them into utilities with `@theme` (`bg-surface`, `text-muted`, `text-base`, `rounded-md`, `min-h-control`...). Screens use those utilities and never write a color or size of their own: Tailwind's own palette is switched off (`--color-*: initial`), so `bg-red-500` does not exist. To change the look, change a variable; nothing else needs to move. The approved prototype is the reference for how screens are laid out.

## How the tokens reach Tailwind

| Kind | Where in `styles.css` | Utility |
|------|----------------------|---------|
| Colors and shadows that change with the theme | `:root` and the two dark blocks, mapped in `@theme inline` | `bg-bg`, `bg-surface`, `bg-surface-2`, `text-fg`, `text-muted`, `border-line`, `border-line-strong`, `bg-hover`, `bg-accent`, `text-on-accent`, `text-accent-text`, `bg-accent-soft`, `text-danger`, `bg-danger-bg`, `bg-scrim`, `shadow-float`, `shadow-panel`, `shadow-ring` |
| Type, radii, heights, breakpoints, motion | `@theme` (the same in both themes) | `font-display`, `font-mono`, `text-xs` … `text-2xl`, `text-kiosk`, `text-num`, `rounded-sm/md/lg/xl`, `h-control`, `min-h-input`, `min-h-field`, `min-h-search`, `min-h-kiosk`, `max-md:`, `max-lg:`, `max-xl:`, `animate-rise`, `animate-panel-in`, `animate-fade-in` |
| Pieces that repeat (buttons, fields, tables, notices, badges, chips) | `web/src/lib/ui.ts` | `ui.button('primary')`, `ui.field`, `ui.table`, `ui.notice('error')`, `ui.badge('low')`, `ui.chip`... and `cx()` to join classes |
| Base look of plain elements (headings, links, inputs, focus ring, reduce motion) | `@layer base` | none: they look right without a class |

`inline` in `@theme inline` makes each utility point at the variable (`bg-surface` is `background: var(--surface)`), so the dark theme changes it without any `dark:` variant.

## Principles

- **Black and white with one accent.** Teal `#14B8A6` marks only the main action of a screen, the current dock section, the "Live" dot and the focus ring.
- **Text on teal is black**, never white (7.9:1 against 2.5:1).
- **Stock states are monochrome**: a ring for below the minimum, an inverted pill with a diamond for out of stock. Red is only for errors and deleting.
- **Built for a plant floor**: 17 px body text, nothing pressed with a finger under 48 px.
- **Useful titles, no slogans**: a title says where you are and what is pending ("Bodega central · 3 items to review").

## Color

| Token | Light | Dark | Use |
|-------|-------|------|-----|
| `--bg` | `#FFFFFF` | `#0B0B0B` | Page background |
| `--surface` | `#FFFFFF` | `#161616` | Dock, cards, fields |
| `--surface-2` | `#F4F4F3` | `#1C1C1C` | Read-only fields, quiet badges, sign-in background |
| `--fg` | `#0B0B0B` | `#F5F5F5` | Text, strong borders, inverted states |
| `--muted` | `#4A4A4A` | `#B4B4B4` | Secondary text |
| `--line` | black 14 % | white 14 % | Separators |
| `--line-strong` | black 55 % | white 60 % | Borders of fields and buttons |
| `--hover` | black 5 % | white 6 % | Hover |
| `--accent` | `#14B8A6` | `#14B8A6` | Main action, active dock dot, live dot, focus |
| `--accent-hover` | `#0FA696` | `#0FA696` | Main action on hover |
| `--on-accent` | `#0B0B0B` | `#0B0B0B` | Text on teal |
| `--accent-text` | `#0F766E` | `#2DD4BF` | Teal used as text (incoming quantities) |
| `--accent-soft` | teal 12 % | teal 16 % | Success notice, incoming movement badge |
| `--danger` / `--danger-bg` | `#B91C1C` / `#FEE2E2` | `#F87171` / red 14 % | Errors and delete only |
| `--on-danger` | `#FFFFFF` | `#0B0B0B` | Text on the delete button |
| `--scrim` | black 32 % | black 60 % | Behind the side panel |
| `--media` | `#0B0B0B` | `#0B0B0B` | Behind the camera video |

The dark theme follows the device until the person picks one with the toggle in the top bar (`lib/theme.ts`). Its values are written twice in `styles.css` (for the device and for the toggle): keep both blocks the same. Only these variables change with the theme; the utilities stay the same.

### Contrast (WCAG AA needs 4.5:1)

| Pair | Light | Dark |
|------|-------|------|
| Text on background | 19.7:1 | 18.1:1 |
| Secondary text on background | 8.9:1 | 9.5:1 |
| Black on teal | 7.9:1 | 7.9:1 |
| Teal as text | 5.5:1 (`#0F766E`) | 10.6:1 (`#2DD4BF`) |
| White on teal | 2.5:1, do not use | 2.5:1, do not use |

## Type

- `--font-display`: Space Grotesk 600, for titles and numbers (`tabular-nums` on quantities).
- `--font-sans`: Inter, falling back to the system font. `--font-mono` for SKUs and codes.
- Scale: `--text-xs` 14 px (badges, shortcuts), `--text-sm` 15 px (metadata, hints, labels), `--text-base` 17 px (body), `--text-lg` 20 px (subtitles, home search), `--text-xl` 26 px (section titles, quantities in lists), `--text-2xl` 30 to 40 px (page titles), `--text-kiosk` 36 to 52 px (product name in the kiosk), `--text-num` 84 to 132 px (stock in the kiosk).
- Labels in sentence case; no tracked capitals or "01 /" numbering.

## Space, radii, heights, shadows

- Space: `--space-1` to `--space-8` = 4, 8, 12, 16, 24, 32, 48, 64 px.
- Space: Tailwind's 4 px grid (`p-2` = 8 px, `gap-6` = 24 px), the same steps as before.
- Radii: `--radius-sm` 8, `--radius-md` 12, `--radius-lg` 16, `--radius-xl` 22, `rounded-full` for pills.
- Heights: `--spacing-control` 48 (buttons, dock items), `--spacing-input` 52 (fields), `--spacing-field` 56 (the Products search), `--spacing-search` 72 (home search), `--spacing-kiosk-input` 112 and `--spacing-kiosk` 160 (kiosk). `ui.button(..., 'small')` is 40 px, only inside table rows.
- `--elevation-float` (`shadow-float`) only on the dock, the site menu and the "saved" notice; `--elevation-panel` (`shadow-panel`) only on the side panel. Everything else is separated by lines, not shadows.
- `--ring` (`shadow-ring`): 3 px teal focus ring on every control.
- Motion: the logo's posts rise once (`animate-rise`), the side panel slides in (`animate-panel-in`), menus and notices fade in (`animate-fade-in`). With "reduce motion" on, the base layer switches every animation and transition off.

## Navigation

Floating dock on top (Home, Products, Movements, Scan, Labels, Alerts with a count, Settings); icons grow under the mouse and the current section has a teal dot. On phones it sits at the bottom and does not grow. On a wide screen the site selector sits in the top left corner and ES / EN, the theme toggle and the user menu (name, role and sign out) in the top right one, at both sides of the dock; below 1100 px they are one row (under the dock, or first on a phone). The live sign stays fixed in the bottom right corner, also in the kiosk. No sidebar.

## Screens of v0.2.0

- **Selects** (`components/ui/Select.tsx`, keyboard and state in `hooks/useSelect.ts`): the app draws its own instead of the native `<select>`. Arrows, Home, End and typing move, Enter, Space or Tab choose, Escape closes. The highlighted option has an inset teal ring and the chosen one a check.
- **Site selector** (`features/sites/components/SiteSelector.tsx`, state in `features/sites/currentSite.ts`): a pill with a pin at the top right. An admin picks a site or "All sites"; an operator only sees their own site. The choice is saved (`trazo.site`) and every screen follows it: the Products stock, the movement history, the home title and recent movements, the side panel's default site and the kiosk.
- **Movement side panel** (`features/movements/components/MovementPanel.tsx`): opens from the right with the movement form (same `POST /movements` and `POST /transfers`, same idempotency key), with a stepper for the quantity and what will be left at the site. Escape, the close button or the scrim close it; focus goes back to the button that opened it. When saved, it closes and a notice confirms it.
- **Kiosk** (`/kiosk`, `features/kiosk/`): full screen, no dock, everything sized to be used from a step away. A USB scanner types into the big field; the product shows with its stock at the kiosk site in `text-num`, and two 160 px buttons, Entry (teal) and Exit, open the side panel. From 1024 px a second column lists today's movements at the site (time, product, quantity, type, user), kept up to date by the live connection; below that width it goes under the first. The header only shows the site selector; theme, full screen and "Exit kiosk" are in a three-dot menu (`hooks/useMenu.ts`). An admin on "All sites" is asked to pick the kiosk's site first.
- **Products filters** (`features/products/hooks/useProductFilters.ts`): search, category and stock chips (All, Below minimum, Out of stock), all in the URL. The table shows the stock in the current site's scope, the stock by site when all sites are shown, and the state badge.
