# GEO Sentinel — Design System

**Status:** Confirmed  
**Apps:** `apps/public`, `apps/user`, `apps/admin`, `packages/ui`, `packages/maps`

---

## 1. Principles

1. **Mission UI, not marketing chrome** — dense, calm, operational.
2. **Privacy-visible** — live vs recorded, Simulated vs Provider, always labeled.
3. **One job per view** — no dashboard clutter on focused flows.
4. **Five states everywhere** — loading, empty, error, active, partial.
5. **Accessible by default** — WCAG 2.2 AA; 44px touch targets.

This is an **existing product design system** for GEO Sentinel. Preserve these tokens and patterns; do not invent parallel palettes.

---

## 2. Color tokens

CSS custom properties (dark default shown). Light theme remaps surfaces while keeping accent semantics.

| Token | Hex | Role |
|---|---|---|
| `--geo-bg` | `#080D18` | App background |
| `--geo-surface` | `#101827` | Panels, sheets |
| `--geo-elevated` | `#172235` | Elevated panels, popovers |
| `--geo-accent` | `#38BDF8` | Primary actions, focus rings |
| `--geo-accent-2` | `#14B8A6` | Secondary accent (teal) |
| `--geo-success` | `#34D399` | Success / healthy |
| `--geo-warning` | `#FBBF24` | Warning / stale |
| `--geo-critical` | `#FB7185` | Critical / alert |
| `--geo-text` | `#F8FAFC` | Primary text |
| `--geo-muted` | `#A4B3C7` | Secondary text, labels |

### Semantic aliases

| Alias | Maps to |
|---|---|
| `--geo-border` | `color-mix(in srgb, var(--geo-muted) 28%, transparent)` |
| `--geo-focus` | `var(--geo-accent)` |
| `--geo-danger` | `var(--geo-critical)` |
| `--geo-live` | `var(--geo-accent-2)` |
| `--geo-simulated` | `var(--geo-warning)` |
| `--geo-provider` | `var(--geo-accent)` |

### Light theme

| Token | Light value | Verified pair |
|---|---|---|
| `--geo-bg` | `#F1F5F9` | Page |
| `--geo-surface` | `#FFFFFF` | Panels. `#0F172A` on this surface is 17.85:1 |
| `--geo-elevated` | `#E8EEF6` | Sheets. Accent on this surface is 5.08:1 |
| `--geo-text` | `#0F172A` | 17.85:1 on `#FFFFFF` |
| `--geo-muted` | `#475569` | 6.92:1 on `#F1F5F9`. Keep this muted hex. |
| `--geo-accent` | `#0369A1` | 5.42:1 on `#F1F5F9`, 5.93:1 on `#FFFFFF`, 5.08:1 on `#E8EEF6` |
| `--geo-on-accent` | `#F8FAFC` | 5.67:1 on `#0369A1`. Dark `--on-accent` stays `#080D18` (9.07:1 on `#38BDF8`). |
| `--geo-accent-2` | `#0F766E` | 5.00:1 on `#F1F5F9`, 5.47:1 on `#FFFFFF` |
| `--geo-success` | `#065F46` | 7.01:1 on `#F1F5F9`, 7.68:1 on `#FFFFFF` |
| `--geo-warning` | `#92400E` | 6.47:1 on `#F1F5F9` |
| `--geo-critical` | `#9F1239` | 7.32:1 on `#F1F5F9`, 8.02:1 on `#FFFFFF` |

### Theme modes

| Mode | Behavior |
|---|---|
| `dark` | Default; tokens above |
| `light` | Light remaps |
| `system` | `prefers-color-scheme` |

Persist preference in owner settings (`/app/settings`); apply via `data-theme` on `<html>`.

---

## 3. Typography

| Role | Family | Weights | Notes |
|---|---|---|---|
| UI / body | **Inter** | 400, 500, 600, 700 | Primary sans |
| Code / IDs / coords (masked) | **JetBrains Mono** | 400, 500 | Monospace only for technical strings |

### Scale

| Token | Size / line | Use |
|---|---|---|
| `--geo-text-xs` | 12 / 16 | Meta, timestamps |
| `--geo-text-sm` | 14 / 20 | Secondary body |
| `--geo-text-md` | 16 / 24 | Body |
| `--geo-text-lg` | 18 / 28 | Section titles |
| `--geo-text-xl` | 24 / 32 | Page titles |
| `--geo-text-2xl` | 32 / 40 | Rare hero (auth only) |

Do **not** use Inter/JetBrains Mono alternatives without updating this doc. Avoid decorative display fonts in app chrome.

---

## 4. Spacing & radius

| Token | Value |
|---|---|
| `--geo-space-1` … `--geo-space-8` | 4, 8, 12, 16, 24, 32, 48, 64 px |
| `--geo-radius-sm` | 6px |
| `--geo-radius-md` | 10px |
| `--geo-radius-lg` | 16px |
| `--geo-touch` | **44px** minimum target |

---

## 5. Layout chrome

### Mobile (< 768px)

- **Bottom navigation** for primary app destinations: Map, Devices, Alerts, Trips, More.
- Top bar: context title + overflow actions.
- Sheets for create/edit flows.

### Desktop (≥ 1280px)

- **Left sidebar** persistent navigation.
- Main canvas + optional right inspector.
- Admin uses denser tables; same tokens.

### Breakpoints (required test viewports)

| Width | Label |
|---|---|
| **320** | Narrow phone |
| **375** | Common phone |
| **768** | Tablet / nav transition |
| **1280** | Desktop sidebar |
| **1920** | Wide desktop |

---

## 6. Five UI states

Every data-backed view must implement:

| State | Pattern |
|---|---|
| **Loading** | Skeleton matching final layout; `aria-busy="true"` |
| **Empty** | Short explanation + one primary CTA |
| **Error** | Inline alert + Retry; no blank screens |
| **Active** | Full content |
| **Partial** | Content + amber “degraded / stale” affordance |

Special overlays (from SPEC): permission-denied, offline, stale-location, expired-session.

---

## 7. Components (packages/ui)

| Component | Notes |
|---|---|
| `Button` | Primary fill is accent; label is on-accent (`#F8FAFC` on light `#0369A1`, `#080D18` on dark `#38BDF8`); danger = critical; min height 44px |
| `IconButton` | 44×44 hit area |
| `Input` / `Select` | Labeled; error text associated via `aria-describedby` |
| `Banner` | Info / warning / critical |
| `EmptyState` | Illustration optional; copy required |
| `Skeleton` | Surface pulse, no layout shift |
| `Badge` | Live, Simulated, Provider, Stale, Offline |
| `Sidebar` / `BottomNav` | Current route announced |
| `MapChrome` | Controls over MapLibre; contrast-safe |

Cards: use only when they contain interaction (list rows, alert actions). Prefer flat surface sections otherwise.

---

## 8. Map (packages/maps)

- MapLibre GL + PMTiles basemap (ADR-005).
- Device markers use accent-2 for live; muted for stale.
- Geofence fill: accent at low opacity; stroke accent.
- Accuracy circle: muted stroke.
- Never put detached promo badges on the map.

---

## 9. Motion

Ship intentional motion (2–3 patterns):

1. **Route fade** — short opacity on view enter (`prefers-reduced-motion: reduce` → instant).
2. **Live pulse** — subtle marker pulse when point refreshes.
3. **Alert entrance** — translate + fade for new alerts.

No continuous decorative glow or parallax.

---

## 10. Accessibility (WCAG 2.2 AA)

| Requirement | Rule |
|---|---|
| Contrast | Text/icons meet AA on bg/surface/elevated |
| Focus | Visible focus ring using `--geo-focus` |
| Targets | ≥ 44×44 px |
| Names | Controls have accessible names |
| Status | Live regions for alerts and connection loss |
| Motion | Honor `prefers-reduced-motion` |
| Keyboard | All primary flows operable without pointer |
| Auth | WebAuthn errors announced to AT |

---

## 11. Content & labeling

| Concept | Label |
|---|---|
| Volatile presence | **Live** |
| Opt-in recording | **Recording** / **Trip** |
| CAMARA sandbox | **Simulated** |
| Real carrier | **Provider** |
| Expired Redis point | **Stale** |
| No session | **Offline** (device) |

Never: “guaranteed authentic”, “tamper-proof”, or auto “spoofing detected” without human-readable evidence caveats.

---

## 12. Implementation notes

- Define tokens in `packages/ui` CSS variables; Tailwind theme extends them.
- Do not hard-code hex in feature apps except token source of truth.
- Theme toggle writes `data-theme="light|dark|system"`.
