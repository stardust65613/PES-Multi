---
name: PES — Quiet archive
description: A paper-and-ink archival interface for personal encrypted storage and its separate Admin ledger.
colors:
  paper: "#f3efe4"
  paper-deep: "#e9e2d1"
  surface: "#fbf8f0"
  surface-raised: "#fffdf7"
  surface-muted: "#eee8da"
  ink: "#1d1b16"
  ink-soft: "#3c382f"
  ink-muted: "#625d52"
  ink-faint: "#6f695c"
  line: "#d5cbb8"
  line-strong: "#b6aa91"
  moss: "#2f4a3b"
  moss-deep: "#1c3025"
  moss-soft: "#e2e9e1"
  oxblood: "#7c2f2a"
  oxblood-deep: "#64231f"
  oxblood-soft: "#f4e4e1"
  brass: "#7a5a26"
  brass-soft: "#f2e8d3"
  amber: "#855515"
  amber-soft: "#f6ead6"
typography:
  display:
    fontFamily: "Literata, Georgia, 'Times New Roman', serif"
    fontSize: "clamp(1.75rem, 1.3rem + 1.3vw, 2.35rem)"
    fontWeight: "600"
    lineHeight: "1.12"
    letterSpacing: "-0.015em"
  heading:
    fontFamily: "Literata, Georgia, 'Times New Roman', serif"
    fontSize: "1.15rem"
    fontWeight: "600"
    lineHeight: "1.25"
  body:
    fontFamily: "Archivo, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: "400"
    lineHeight: "1.5"
  label:
    fontFamily: "Archivo, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "0.75rem"
    fontWeight: "600"
    letterSpacing: "0.04em"
  mono:
    fontFamily: "ui-monospace, 'SFMono-Regular', Menlo, Consolas, monospace"
    fontSize: "0.84rem"
    lineHeight: "1.6"
rounded:
  sm: "2px"
  md: "4px"
spacing:
  xs: "8px"
  sm: "12px"
  md: "14px"
  lg: "20px"
  xl: "26px"
components:
  button-primary:
    backgroundColor: "{colors.moss}"
    textColor: "{colors.surface-raised}"
    rounded: "{rounded.sm}"
    padding: "8px 14px"
    height: "38px"
  button-primary-hover:
    backgroundColor: "{colors.moss-deep}"
    textColor: "{colors.surface-raised}"
    rounded: "{rounded.sm}"
    padding: "8px 14px"
    height: "38px"
  button-secondary:
    backgroundColor: "{colors.surface-raised}"
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "8px 14px"
    height: "38px"
  button-danger:
    backgroundColor: "{colors.oxblood}"
    textColor: "{colors.surface-raised}"
    rounded: "{rounded.sm}"
    padding: "8px 14px"
    height: "38px"
  input:
    backgroundColor: "{colors.surface-raised}"
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "9px 12px"
    height: "42px"
  panel:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
    padding: "20px"
  stamp:
    backgroundColor: "{colors.surface-muted}"
    textColor: "{colors.ink-muted}"
    rounded: "{rounded.sm}"
    padding: "2px 8px"
---

# Design System: PES — Quiet archive

## Overview

**Creative North Star: "Quiet archive"**

PES is a private, LAN-hosted archive, not a cloud dashboard. The interface is built from paper, ink, ruled ledgers, and stamp-like state markers so that people can read the state of an encrypted Vault or an account record at a glance. The user site is calm and personal: a light paper shell with a moss identity and generous reading rhythm. The Admin site is the darker, denser ledger side: an ink-pine rail with brass accents and an ivory working surface, governing accounts without ever implying access to private files or keys.

The visual direction is pinned by the product brief. It rejects neon security tropes, glassmorphism, floating gradient blobs, oversized rounded cards, and generic SaaS dashboard grids. Warm ivory is deliberate: the paper ground is part of the archive metaphor, and the contrast checker's generic cream-palette warning is waived for this brief as long as every text token clears WCAG AA contrast. Typography carries the hierarchy; borders and spacing carry structure; color is reserved for state and role.

**Key Characteristics:**
- Warm ivory paper ground with lifted near-white reading surfaces and hairline rules.
- Deep moss for primary actions and user navigation; dark pine for the Admin rail; oxblood for destructive/disabled states; brass for administrative and archival accents.
- Literata editorial serif for display and section titles; Archivo sans for body and controls; monospace only for IDs, timestamps/tokens, and technical data.
- Ruled ledger tables with uppercase column heads replace generic card grids for tabular data.
- Square-edged stamp badges carry account, Vault, session, and invitation states.
- One-time secrets (Recovery Keys and invitation tokens) are surfaced once in a dedicated secret box, with copy and saved-confirmation controls, then removed from UI state.

## Colors

The palette reads as archival paper, ink, moss, oxblood, and aged brass. Every text color is chosen to clear WCAG AA on its background; brass was deepened from its decorative value so small administrative labels remain readable.

### Primary
- **Moss** (`#2f4a3b`): primary actions, focus ring, links, user-site active navigation, and healthy/Vault-unlocked states.
- **Deep Pine** (`#1c3025`): hover for primary actions, the Admin rail background, and the auth-page aside.

### Secondary
- **Oxblood** (`#7c2f2a`): destructive actions, error messages, and disabled-account states. **Deep Oxblood** (`#64231f`) is its hover/text tone.
- **Brass** (`#7a5a26`): administrative markers, token panels, role stamps, and the Admin rail brand accent. Used sparingly.

### Tertiary
- **Amber** (`#855515`): pending-account states, Vault lock warnings, and cautionary notices.
- **Soft accents** (`moss-soft #e2e9e1`, `oxblood-soft #f4e4e1`, `brass-soft #f2e8d3`, `amber-soft #f6ead6`): tinted backgrounds for stamps, alerts, and token panels only.

### Neutral
- **Paper** (`#f3efe4`): page ground. **Paper Deep** (`#e9e2d1`) is reserved for subtle tonal layering.
- **Surface** (`#fbf8f0`) and **Surface Raised** (`#fffdf7`): panels, cards, inputs, and dialog surfaces. **Surface Muted** (`#eee8da`) is for table heads and quiet inset boxes.
- **Ink** (`#1d1b16`): headings and primary text. **Ink Soft** (`#3c382f`): body controls and secondary labels. **Ink Muted** (`#625d52`): hints, metadata, and ledger headers. **Ink Faint** (`#6f695c`): placeholders only.
- **Hairline** (`#d5cbb8`) and **Line Strong** (`#b6aa91`): borders, dividers, table rules, and field outlines.

### Named Rules
**The Paper-and-Ink Rule.** Structure comes from typography, spacing, and hairline rules on warm paper; never use photographic backgrounds, neon gradients, or glass effects to create hierarchy.

**The State-Color Rule.** Color accents encode role or state: moss for healthy/primary, amber for pending/caution, oxblood for destructive/disabled, brass for administrative/archival. Never use accent color decoratively on neutral content.

## Typography

**Display / Body / Label-Mono Fonts:** Literata for display and panel titles, Archivo for interface body and controls, and the system monospace stack for IDs and secret material. Literata gives page titles an editorial, catalogued weight; Archivo keeps dense operational text legible; monospace is strictly technical.

### Hierarchy
- **Display** (Literata 600, `clamp(1.75rem, 1.3rem + 1.3vw, 2.35rem)`, 1.12 line-height, -0.015em tracking): page titles; auth titles use a slightly tighter clamp around 2.3rem.
- **Headline** (Literata 600, `1.15rem` panel titles; auth aside `clamp(2rem, 3.2vw, 3.1rem)`): section and aside headings.
- **Title** (Archivo 600, `0.84rem`–`0.9rem`): navigation labels and emphasis in dense rows.
- **Body** (Archivo 400/500, `0.9375rem`, 1.5 line-height; tables `0.86rem`; hints `0.8rem`): reading copy and ledger cells. Page ledes are capped at `58ch` for readable line length.
- **Label** (Archivo 600/700, `0.75rem`–`0.78rem`, uppercase, 0.04–0.1em tracking): field labels, table column heads, stamps, and rail metadata. Functional text never drops below 12px.
- **Mono** (system monospace, `0.82rem`–`0.84rem` with `word-break: break-all` for secrets): invitation tokens, IDs, and technical identifiers.

## Layout

Both applications use a full-height shell with a fixed-width navigation rail and a fluid content column.

- **User shell:** `232px` left paper sidebar on desktop (`MainLayout.vue`), with a `64px` topbar in the content column. Below `900px` the sidebar becomes an off-canvas drawer with a scrim and menu/close controls; below `560px` page actions stack and controls go full-width.
- **Admin shell:** `240px` dark pine rail (`AdminLayout.vue`) with the same `64px` topbar. It collapses into an off-canvas drawer below `900px`. The overview stat strip collapses from three columns to one below `900px`.
- **Content rhythm:** panels use `20px` padding, `14–18px` vertical gaps, and `26px` page-head bottom spacing with a hairline rule. Forms use `14px` column gaps and `16px` field spacing; fields stack below `620px`.
- **Auth shell:** two-column layout (dark moss aside + centered `440px` form card) on desktop; stacks below `860px` with the aside reduced to a compact brand banner.
- **Ledger tables:** full-width ruled tables with `12px 14px` cell padding, uppercase `0.75rem` headers, horizontal scroll inside `.table-wrap` on narrow widths. On mobile list views the files panel adds `12px` inset so scrollable content never sits flush against the panel border.
- **Spacing scale observed:** 8, 10, 12, 14, 16, 18, 20, 22, 26px; radii `2px` (controls/stamps) and `4px` (panels/dialogs).

## Elevation & Depth

Depth is mostly flat and tonal: paper (page) → surface (panel) → raised (inputs, buttons, dialog). Panels receive a low ambient shadow that reads like a sheet lifted slightly from the page, not a floating app card.

**Shadow Vocabulary**
- `--shadow-paper: 0 1px 2px rgba(29, 27, 22, 0.06), 0 10px 30px -18px rgba(29, 27, 22, 0.34)` — panels and auth cards.
- **Focus ring:** `0 0 0 2px var(--paper), 0 0 0 4px var(--moss)` (or brass on the dark rail) — visible keyboard focus on all interactive elements.
- **Preview modal:** paper-colored scrim with backdrop blur/dim; dialog sits on `surface` with a hairline border.

**The Sheet-on-Paper Rule.** Surfaces may lift subtly from the page; they must not stack layered floating cards or use large drop shadows. Use spacing and hairline rules before adding another container.

## Shapes

Corners are architectural and restrained: `2px` for buttons, inputs, stamps, and small controls; `4px` for panels, modals, and cards. Stamps are square-cornered bordered labels, not pills. The brand mark is a square seal containing the serif “P”. Borders are consistently `1px`; active Admin rail items use a full hairline border and tinted background rather than a side-tab strip.

**The Stamp Rule.** Status is always expressed as an inline, bordered uppercase stamp (`ACTIVE`, `PENDING`, `DISABLED`, `ADMIN`, `USER`, `OUTSTANDING`, `REVOKED`, `REDEEMED`) with a state-tinted background, never as a colored dot alone.

## Components

### Buttons
**Character:** quiet, tactile paper buttons with clear hierarchy and square corners.
- Primary: moss fill (`#2f4a3b`), raised-white text, `38px` minimum height, `8px 14px` padding, full-border, hover to deep pine, `1px` press translation.
- Secondary: raised surface, `line-strong` border, ink text; hover to muted surface.
- Danger: oxblood fill or oxblood outline on raised surface; hover deepens to deep oxblood.
- Ghost/icon: transparent until hover; icon buttons are `36px` squares. Disabled controls use `opacity: 0.55` and remain non-interactive.
- Small actions in ledgers use `.btn-sm` (`30px` minimum height, `0.78rem`) to keep dense tables compact.

### Inputs and Form Controls
**Character:** ruled-paper fields with clear outlines and no floating labels.
- Inputs/selects/textarea: `42px` minimum height, `1px` `line-strong` border, `2px` radius, raised surface, `9px 12px` padding. Focus switches border to moss with a soft 3px moss halo. Placeholders use the AA-safe ink-faint tone.
- Labels are uppercase Archivo `0.78rem` with `0.04em` tracking. Errors appear as oxblood alert bars with an icon and `role="alert"`; success uses moss with `role="status"`.
- Checkbox confirmation rows are used before dismissing one-time secrets; the continue action stays disabled until checked.

### Panels and Ledger Tables
**Character:** folio pages in a working archive.
- Panels: raised surface, `1px` hairline border, `4px` radius, paper shadow, optional `.panel-head` with bottom rule and `20px` body padding.
- Ledger tables: muted header band, uppercase `0.75rem` column labels, `0.86rem` rows, hairline row rules, hover tint. Empty, loading, and error states are centered `.empty-state` blocks that name the next action.

### Stamps and Alerts
**Character:** rubber-stamp record keeping.
- Stamps: `0.75rem` uppercase bold text, `1px` border in currentColor, `2px 8px` padding, tinted state background, no wrap.
- Alerts: `12px 14px` padding, hairline border, icon + text; warning amber, danger oxblood, info moss. Used for uninitialized setup, wrong-role notices, locked Vault, and token warnings.

### Navigation
**Character:** a catalog spine.
- User sidebar: paper ground, moss-tinted active item with bold text, topbar status stamps (`ADMIN`/`USER`, `ACTIVE`) and sign-out action. Admin link appears only for Admin accounts.
- Admin rail: pine ground with brass brand text, ivory links, active item with full brass hairline border and tinted fill, governance-scope note, and footer link to the user site. Mobile uses an off-canvas drawer with a scrim.

### Auth Surfaces and One-Time Secrets
**Character:** a ledger card removed from a cabinet.
- Auth shell: dark pine aside with serif thesis statement and a centered auth card capped at `440px`; the card enters with a 420ms rise and respects reduced motion.
- Secret box: monospace block on muted paper with `word-break: break-all`, select-all, copy button with `Copied` feedback, and a required saved-confirmation checkbox. The Recovery Key / invitation token is rendered only in this panel; after dismissing, it is cleared from reactive state and never stored in browser storage.

## Do's and Don'ts

### Do:
- **Do** use the paper/ink/moss/oxblood/brass tokens from `frontend/shared/archive.css`; add new values as tokens, not one-off hex codes.
- **Do** keep the Admin rail deep pine and denser than the user site; preserve the shared stamp, button, field, and ledger language across both.
- **Do** reserve monospace and secret boxes for keys, tokens, IDs, and technical metadata; clear one-time secrets immediately after explicit dismissal.
- **Do** keep functional text at `0.75rem` (12px) or larger and verify contrast reaches WCAG AA on the actual surface.
- **Do** use ledger tables for tabular data and `.table-wrap` for horizontal scroll; give mobile list panels inset padding.
- **Do** maintain keyboard focus rings, semantic labels, `role="alert"`/`role="status"` feedback, and reduced-motion handling.

### Don't:
- **Don't** replace the warm ivory paper ground with generic white, glass gradients, or neon security styling; the warm-off-white detector warning is an accepted brief-pinned exception, not a call to change the palette.
- **Don't** add kicker/eyebrow labels above headings, side-tab borders on navigation, or decorative glyph icons; use the authored stroke icon set.
- **Don't** use rounded pill badges, large `12px+` radii, or card grids for ledger data.
- **Don't** surface Recovery Keys, invitation tokens, passwords, or private file metadata anywhere outside their explicit one-time UI and safe API fields.
- **Don't** let the Admin interface imply access to another user's Vault, files, or keys.
