# Design

Approved direction: **Pathflow** (B4, 2026-12-08), refining the earlier Quiet workspace into a warmer, more modern productivity tool inspired by Todoist. The previous utilitarian page and the first Quiet pass are superseded; do not reintroduce raw bulleted skill lists, giant empty cards, or generic admin-page patterns.

## Concept

A calm, high-clarity workspace: a warm-stone sidebar with the four numbered steps and an always-visible summary, a crisp white main canvas with a centered reading column, hairline dividers, and a single indigo accent. The product name is **Pathflow**; do not hardcode a fake user persona.

## Surfaces

- **Sidebar** uses `--surface-2` (`#F5F1EA`) with a 1px right border; the main canvas is pure white.
- **Cards** use a 1px `--line` border, 12px radius, and no heavy shadow. Active nav items and the selected segment may use `0 1px 2px rgba(29,28,22,.05)`.
- **Use the column.** Main content is centered at ~768px (`max-w-3xl`) with 40–48px padding; do not stretch forms edge-to-edge or leave a giant empty right half.

## Color

| Token | Value | Use |
| --- | --- | --- |
| `--bg` | `#FAF7F2` | App/sidebar canvas |
| `--surface` | `#FFFFFF` | Main workspace, cards |
| `--surface-2` | `#F5F1EA` | Sidebar, subtle containers |
| `--surface-3` | `#EFEAE1` | Hover, segmented track |
| `--line` | `#E5E0D8` | Hairline borders/dividers |
| `--text` | `#1D1C16` | Primary text |
| `--muted` | `#57534E` | Secondary text |
| `--accent` | `#4338CA` | Primary actions, active step, progress |
| `--accent-soft` | `#EEF2FF` | Selected/next-step tint, focus halo |
| `--danger` | `#B02D23` | Destructive, missing |
| `--danger-soft` | `#FFEDEA` | Missing pill |
| `--success` | `#15803D` | Matched/completed |
| `--success-soft` | `#DCFCE7` | Matched pill |
| `--warning` | `#B45309` | Partial |
| `--warning-soft` | `#FEF3C7` | Partial pill |

- **One accent.** Semantic colors only for state (success/warning/danger).
- No gradients, multiple brand colors, or heavy shadows.

## Typography

- **Display:** `"Wix Madefor Display"` for the page title and section headings.
- **Body:** `"Instrument Sans"` for labels, rows, and copy.
- **Mono:** `"Red Hat Mono"` for counts, metrics, and API/model identifiers. Step buttons now use Material Symbols icons (`person`, `troubleshoot`, `route`, `auto_awesome`) instead of the former numeric `01`–`04` prefixes (B5).
- Load from Google Fonts CDN (`preconnect`, `display=swap`); icons from Material Symbols Outlined. System fallbacks: `ui-sans-serif, system-ui, sans-serif` and `ui-monospace, monospace`.
- Scale: display 28–36px/700, headline 20px/600, title 14–16px/600, body 13–15px/400, label 11–14px/500–600, mono 12px/500.
- No tiny uppercase on every label; use it only for the `CURRENT SKILLS`/metric labels.

## Spacing & layout

- 4px/8px rhythm; card padding 20–24px; row padding 12–16px.
- Sidebar 288px; main max-width ~768px; page margin 32–48px.
- Desktop: sidebar + main. <=980px: sidebar becomes a top block with a horizontal step row; content stacks. <=640px: 16–24px padding.
- Step buttons carry a Material Symbols icon, neutral when inactive and indigo when active; the active step is a white card with a hairline border and subtle shadow.

## Components

- **Sidebar summary:** active goal, `NN% ready` (mono accent), readiness bar, gap count, path progress, AI status/mode. Always visible; this replaces the old top strip.
- **Skill rows:** status icon + name + level pill + remove; expand to edit level, years, and note.
- **Combobox:** taxonomy search with a name + path dropdown; never create free-text skills.
- **Metric strip:** three cells with hairline dividers; readiness, missing, estimated effort.
- **Skill matrix:** filter chips All/Missing/Matched; status icon, current → target, status pill.
- **Path phases:** phase header + estimated weeks; step rows with completion circle, title, hours/focus, tag, Up next, Start module; expand for note + Mark complete.
- **Buttons:** primary indigo, secondary white/bordered, destructive coral outline, ghost; 8px radius; 32–36px height; press scale 0.98.
- **Inputs:** 8px radius, hairline border, clear focus ring (`--accent` + soft halo).
- **Empty states:** a short sentence and a next action; never a blank card.
- **Activity pill:** fixed bottom-right (`bottom: 20px`, `right: 20px`, `z-index: 90`), white surface with a `1px solid var(--line)` hairline border, `--radius-full`, soft shadow `0 4px 16px rgba(29, 28, 22, 0.08)`, `8px 14px` padding, `8px` gap, `13px/18px var(--font-body)` in `var(--muted)`, and a `14px` `var(--accent)` Material Symbols `progress_activity` spinner. `pointer-events: none` at all times, no backdrop, never in the tab order. Shown iff a request is pending; toggles `.is-active` with `opacity` and `visibility`, announced via `role="status"` / `aria-live="polite"`.

## Motion

- 120ms ease-out for background/border/transform; 200ms `cubic-bezier(.2,0,0,1)` for surfaces.
- No animation on step switching, typing, or keyboard navigation.
- Respect `prefers-reduced-motion`; disable transitions/smooth scrolling.
- Activity pill: fades via `opacity` (`--transition-surface`, 200ms) with a delayed `visibility` so fade-out completes before leaving the paint tree; the spinner rotates continuously (`activity-spin`, 900ms linear infinite). Under `prefers-reduced-motion: reduce`, both the fade and the spin are disabled — the pill appears/disappears instantly with a static icon.

## Interaction

- Hover, `:focus-visible` (accent ring), and `:active` states on every control.
- Busy/disabled states for saves, AI actions, gap restore, and step updates.
- Success toast `role=status`; error `role=alert`.
- Icons are `aria-hidden`; icon-only buttons have `aria-label`.

## Anti-patterns

- Raw `<ul>` skill lists, default gray buttons everywhere, giant single-card layouts, empty suggestion cards, tiny uppercase labels on everything, gradients, heavy shadows, multiple accents, fake personas, dead controls (e.g. a notification bell with no backend), or motion on high-frequency actions.

<!-- 2026-12-08: Pathflow direction chosen from the Stitch design; supersedes Quiet. -->
