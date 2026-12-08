# Design

Approved direction: **Quiet workspace** (B4, 2026-12-07). The previous utilitarian page read as a 2000s admin form: a giant white card containing a raw bulleted skill list, tiny generic buttons, and unused horizontal space. Do not reintroduce that pattern.

## Concept

A calm, product-grade workspace: a left step rail, a compact sticky summary, and a two-column canvas built from dense rows and quiet surfaces. One indigo accent, warm neutrals, clear type hierarchy, no decorative gradients or heavy shadows.

## Surfaces

- **Raised surfaces (cards, metric strips) use a 1px warm border (`--line`) and 13px radius; no heavy drop shadows.**
  Why: the workspace should feel light and precise, not like floating marketing cards.
- **Never place a raw `<ul>` of skills inside a card.** Taxonomy is a compact row list or table with name, path, category, and a small add action.
- **Use the width.** At ≥1100px, content is a two-column grid (taxonomy `1.35fr`, profile/goal `0.85fr`); no giant card with an empty right half.

## Color

| Token | Value | Use |
| --- | --- | --- |
| `--bg` | `#f5f4f1` | App canvas |
| `--surface` | `#ffffff` | Cards, metric strip |
| `--surface-2` | `#f7f6f3` | Segmented controls, chips, hover |
| `--line` | `#e7e4de` | Borders and dividers |
| `--text` | `#1d1b18` | Primary text |
| `--muted` | `#706b64` | Secondary text |
| `--accent` | `#4f46e5` | Primary actions, active step, progress |
| `--accent-soft` | `#eef0ff` | Focus ring, selected/add hover |
| `--danger` | `#b91c1c` | Destructive actions |
| `--success` | `#15803d` | Success/status |

- **One accent.** Do not use multiple brand colors or gradients.
- Semantic colors only for state (success, warning, danger); role/AI badges stay quiet.

## Typography

- System UI stack; no external fonts.
- Page title: 26–28px, weight 680, letter-spacing -0.03em.
- Section title: 14px, weight 680.
- Body: 13–13.5px; metadata: 10–11px; use uppercase tracking only for metric labels, not every label.
- No default browser bullet lists, underlines on non-links, or tiny 10px body text.

## Spacing & layout

- App shell: 236px left rail; main content max-width 1180px; 28–32px horizontal padding.
- Two-column content at ≥1100px; stack below 980px.
- 8px spacing rhythm; card padding 18px; row padding 9–10px.
- Sticky summary strip with goal, gap, progress, AI status/mode; left rail remains fixed on desktop.

## Components

- **Step rail:** numbered steps (`01`–`04`), active step is a white card with border and accent number; mobile becomes a horizontal step row.
- **Taxonomy:** search field + compact rows; add action is a 28px outline square with `+`; added rows dim.
- **Profile/goal:** current skills rows with level/experience; segmented goal type; target chips; primary Save.
- **Buttons:** primary indigo, secondary white/bordered, ghost transparent, destructive red; 9px radius; 28–36px height; press scale 0.98.
- **Metric strip:** four cells separated by hairlines; progress bar; AI status.
- **Empty states:** a short sentence and a next action, never a blank card or dead section.

## Motion

- 140ms ease-out for background/border/transform; no `transition: all`.
- No animation on step switching, typing, or keyboard navigation.
- Respect `prefers-reduced-motion`; disable transitions/smooth scrolling.

## Interaction

- Hover, `:focus-visible` (accent ring), and `:active` states on every control.
- Busy/disabled states for saves, AI actions, gap restore, and step updates.
- Success toast `role=status`; error `role=alert`.

## Anti-patterns

- Raw `<ul>` skill lists, default gray buttons everywhere, giant single-card layouts, empty suggestion cards, tiny uppercase labels on everything, gradients, heavy shadows, or motion on high-frequency actions.

<!-- 2026-12-07: "o design ainda está bem ruim. Parece página web dos anos dois mil." Approved direction: Quiet (prototype picker). -->
