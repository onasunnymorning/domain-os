---
name: "RSP Tranquil Cockpit"
description: "Quiet, single-pane frosted glass design system for Registry Service Platform portfolios, set over a subtle animated night sky (dark) or coastal forest (light)."
---

## Overview

The **RSP Tranquil Cockpit** design system unifies three role-based workspaces (**Registry Operator**, **Registrar**, and **Admin**) inside a calm, single-pane frosted glass workspace. Rather than neon accents or multi-color LED status dots, it uses quiet translucent glass (`backdrop-blur-xl`), hairline specular edges, and generous breathing room—establishing a serene cockpit for well-planned portfolio decisions.

In dark mode, the glass pane floats gently above a subtle, slow-drifting **night sky** backdrop. In light mode, it rests over a soft **coastal forest & mist** backdrop. The background stays understated so data and plain-language insights remain the sole focal point.

## Colors

A calm, desaturated palette designed for effortless legibility over frosted glass: twilight indigo-slate (`#0D141E`) and mist-blue (`#AACBE1`) in dark mode, paired with morning mist (`#F8F9FF`) and slate-ocean (`#355668`) in light mode. Semantic hues are muted and natural—eucalyptus sage for growth, warm driftwood sand for demo/caution, and soft terracotta rose for decline.

- **Primary (`primary` / `primary-container`):** Active period/TLD focus and primary workspace actions.
- **Secondary (`secondary`):** Muted eucalyptus sage for positive net adds.
- **Tertiary (`tertiary`):** Warm sand for `DEMO DATA` and subtle caution notes.
- **Error (`error`):** Soft terracotta rose for declining TLDs and deletion drivers.

```yaml
colors:
  light:
    primary: "#355668"
    on-primary: "#FFFFFF"
    primary-container: "#4E6E81"
    on-primary-container: "#D7EEFF"
    secondary: "#406658"
    on-secondary: "#FFFFFF"
    secondary-container: "#BFE9D7"
    on-secondary-container: "#446A5C"
    tertiary: "#654E2C"
    on-tertiary: "#FFFFFF"
    tertiary-container: "#7F6642"
    on-tertiary-container: "#FFE8CC"
    error: "#974546"
    on-error: "#FFFFFF"
    error-container: "#FFDAD8"
    on-error-container: "#792E30"
    background: "#F8F9FF"
    on-background: "#151C26"
    surface: "#F8F9FF"
    surface-dim: "#D4DAE8"
    surface-bright: "#F8F9FF"
    surface-container-lowest: "#FFFFFF"
    surface-container-low: "#EFF3FF"
    surface-container: "#E7EEFD"
    surface-container-high: "#E2E8F7"
    surface-container-highest: "#DCE3F1"
    on-surface: "#151C26"
    surface-variant: "#DEE3E8"
    on-surface-variant: "#42474C"
    outline: "#72787C"
    outline-variant: "#C2C7CC"
    inverse-surface: "#2A313C"
    inverse-on-surface: "#EBF1FF"
    inverse-primary: "#AACBE1"
  dark:
    primary: "#AACBE1"
    on-primary: "#113445"
    primary-container: "#4E6E81"
    on-primary-container: "#D7EEFF"
    secondary: "#A6CFBE"
    on-secondary: "#0F372B"
    secondary-container: "#2A5043"
    on-secondary-container: "#98C1B0"
    tertiary: "#E2C197"
    on-tertiary: "#402D0E"
    tertiary-container: "#7F6642"
    on-tertiary-container: "#FFE8CC"
    error: "#FFB3B1"
    on-error: "#5B181C"
    error-container: "#792E30"
    on-error-container: "#FFDAD8"
    background: "#0D141E"
    on-background: "#DCE3F1"
    surface: "#0D141E"
    surface-dim: "#0D141E"
    surface-bright: "#333A45"
    surface-container-lowest: "#080F18"
    surface-container-low: "#151C26"
    surface-container: "#19202A"
    surface-container-high: "#232A35"
    surface-container-highest: "#2E3540"
    on-surface: "#DCE3F1"
    surface-variant: "#42474C"
    on-surface-variant: "#C2C7CC"
    outline: "#8C9196"
    outline-variant: "#42474C"
    inverse-surface: "#DCE3F1"
    inverse-on-surface: "#2A313C"
    inverse-primary: "#426275"
```

## Typography

A three-role type system built for scannable hierarchy on mobile and dense telemetry on desktop: **Mulish** for confident, geometric headlines; **Geist** for crisp UI labels and quick-answer prose; and **Geist Mono** for TLD suffixes, registrar handles, schema versions, and tabular metrics. Every metric figure uses `tabular-nums` so columns and deltas align cleanly.

```yaml
typography:
  display-lg:
    fontFamily: "Mulish"
    fontSize: 40px
    fontWeight: 700
    lineHeight: 48px
    letterSpacing: -0.5px
  display-lg-mobile:
    fontFamily: "Mulish"
    fontSize: 28px
    fontWeight: 700
    lineHeight: 34px
    letterSpacing: -0.25px
  headline-lg:
    fontFamily: "Mulish"
    fontSize: 32px
    fontWeight: 700
    lineHeight: 38px
    letterSpacing: -0.25px
  headline-lg-mobile:
    fontFamily: "Mulish"
    fontSize: 24px
    fontWeight: 700
    lineHeight: 30px
    letterSpacing: -0.2px
  headline-md:
    fontFamily: "Mulish"
    fontSize: 22px
    fontWeight: 700
    lineHeight: 28px
    letterSpacing: -0.1px
  title-md:
    fontFamily: "Geist"
    fontSize: 16px
    fontWeight: 600
    lineHeight: 22px
    letterSpacing: 0px
  body-md:
    fontFamily: "Geist"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 21px
    letterSpacing: 0px
  body-sm:
    fontFamily: "Geist"
    fontSize: 13px
    fontWeight: 400
    lineHeight: 18px
    letterSpacing: 0px
  label-lg:
    fontFamily: "Geist"
    fontSize: 14px
    fontWeight: 600
    lineHeight: 18px
    letterSpacing: 0.1px
  label-md:
    fontFamily: "Geist"
    fontSize: 12px
    fontWeight: 500
    lineHeight: 16px
    letterSpacing: 0.2px
  label-sm:
    fontFamily: "Geist"
    fontSize: 11px
    fontWeight: 500
    lineHeight: 14px
    letterSpacing: 0.3px
  mono-md:
    fontFamily: "Geist Mono"
    fontSize: 13px
    fontWeight: 500
    lineHeight: 18px
    letterSpacing: 0px
  mono-sm:
    fontFamily: "Geist Mono"
    fontSize: 11px
    fontWeight: 500
    lineHeight: 14px
    letterSpacing: 0.2px
```

## Layout & Spacing

A **Fluid Grid** on mobile (`390px` viewport, `16px` page margins, `12px` card gutters) scaling up to a **12-column Fixed-Max-Width Grid** (`1280px` max width, `24px` gutters) on desktop. Spacing follows a strict `4px` base grid (`4px`, `8px`, `12px`, `16px`, `24px`, `32px`). On mobile, multi-column KPI rows stack into 2-column grids for compact metrics and 1-column stacks for Q&A cards.

```yaml
spacing:
  gutter-xs: 4px
  gutter-sm: 8px
  gutter-md: 12px
  gutter-lg: 16px
  gutter-xl: 24px
  section: 32px
  page-margin: 16px
```

## Elevation & Depth

Hierarchy relies on **tonal surface layering** paired with **1px low-contrast hairline borders** (`outline-variant` at subtle opacity) rather than heavy drop shadows. Ground sits at `surface` (`#0E131F`), cards sit on `surface-container-low` (`#161B28`), interactive chips and nested wells sit on `surface-container` (`#1A1F2C`), and active popovers or sticky action bars elevate to `surface-container-high` (`#252A37`).

## Shapes

Crisp, technical geometry with restrained rounding: cards and metric tiles use `12px` (`md`), interactive buttons and inputs use `8px` (`DEFAULT`), status pills and quick-question chips use `9999px` (`full`), and inner badges step down to `6px` (`sm`).

```yaml
rounded:
  sm: 6px
  DEFAULT: 8px
  md: 12px
  lg: 16px
  full: 9999px
```

## Motion & Micro-interaction

Motion is crisp, immediate, and functional—never decorative. Interactive state changes (chip toggles, button presses, Q&A answer reveals) resolve in `120ms` with `ease-out`. Panel transitions and drawer reveals take `220ms` with a decelerating curve. Honours `prefers-reduced-motion` and animates only `transform`, `opacity`, and color.

```yaml
motion:
  state-change:
    duration: 120ms
    delay: 0ms
    timingFunction: ease-out
  surface-enter:
    duration: 220ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0, 0, 1)
  surface-exit:
    duration: 150ms
    delay: 0ms
    timingFunction: cubic-bezier(0.3, 0, 1, 1)
```

## Voice & Content Strategy

- **Tone:** Direct, analytical, and reassuring—like a senior registry engineer giving you the headline first. Avoid marketing fluff.
- **Capitalisation:** Sentence case for headings, questions, and body copy; uppercase only for compact `11px` micro-labels (`30D MOVERS`, `SYNTHETIC PREVIEW`).
- **Terminology:** Use exact RSP domain terms consistently: *Registry Operator*, *Registrar*, *TLD / Suffix*, *Net Adds*, *EPP*, *Zone*.
- **Button Labels:** Action-verb + object (*Claim .pulse Workspace*, *Explore Live Registrars*, *Ask RSP*).
- **Numbers & Dates:** Always use `tabular-nums`, compact K/M suffixes on KPI tiles (`12.6M`, `+1,420`), and explicit percentages (`+8.4%`, `99.98%`).

## Components

Component implementations live as individual HTML sticker sheet files in
`components/` of the Stitch project (see [README.md](README.md)). Each file contains the canonical, styled HTML components with
`<!-- COMPONENT: name -->` comment markers.

- **Button** → `components/button.html` — `button-primary`, `button-icon`, `button-with-icon`
- **Card** → `components/card.html` — `card-elevated`, `card-action`, `card-interactive`, `card-interactive-2`
- **Chip** → `components/chip.html` — `chip-action`, `chip-input`, `chip-with-icon`
- **Typography** → `components/typography.html` — `typography-display`, `typography-body`, `typography-label`
