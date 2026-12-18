# UI design sources

The frontend's look comes from a Google Stitch project. This directory holds the two documents from that project that the code is written against, so that a rule in `frontend/app/globals.css` can be traced to where it came from.

| File | What it is |
|---|---|
| [`MVP_DESIGN_BRIEF.md`](MVP_DESIGN_BRIEF.md) | Product direction: portfolio-first, three workspaces, the MVP screens and the test they must pass. |
| [`DESIGN.md`](DESIGN.md) | The design system: palette, type scale, spacing, radii, motion, voice. |

Where the two disagree, the brief wins: it is the later document. Two known differences:

- `DESIGN.md` describes frosted-glass panes over a night sky and a coastal forest. The brief replaced that with a **borderless editorial** canvas over `bg_twilight_horizon_dark.jpg` and `bg_sky_clouds_light.jpg`. Those are the two images in `frontend/public/backdrops/`.
- The hex values in the "Elevation & Depth" prose of `DESIGN.md` do not match its own palette table. The palette table is what the code uses.

## Where the tokens live

All of it is in [`frontend/app/globals.css`](../../frontend/app/globals.css). The shadcn variable names the primitives already used are kept, and each carries a design token:

| In the code | Design token |
|---|---|
| `primary` | primary (slate-ocean / mist-blue) |
| `success` | secondary (eucalyptus sage): growth |
| `warning` | tertiary (warm sand): caution, demo data |
| `destructive`, `error` | error (soft terracotta): decline |
| `info` | primary-container / primary: neutral notices |
| `background` | surface |
| `card` | surface-container-lowest / -low, translucent over the backdrop |
| `popover` | surface-container-lowest / -high, opaque |
| `secondary`, `muted`, `accent` | surface-container-high, surface-container, surface-container-highest |
| `muted-foreground` | on-surface-variant |
| `border` | outline-variant at reduced opacity |
| `surface-lowest` … `surface-highest` | the surface-container ladder |

Note that `secondary` in the code is shadcn's quiet button surface, not the design's "secondary" colour. The design's secondary is `success`.

## Colour in components

Components take colour from these tokens and never from Tailwind's built-in palette (`text-orange-600`, `bg-emerald-50`). `frontend/lib/__tests__/noHardcodedPalette.test.ts` fails the build on one.

A panel that has to stay dark in both themes, such as the DNSSEC visualizer or the raw diff in the state-diff dialog, puts the `dark` class on its container. Every token beneath it then resolves to its dark value, so the panel uses the same token names as everything else.

Two places still carry literal colours, both because the consumer cannot read a CSS variable: the Mermaid theme in `WorkflowDocViewer.tsx` (dark-palette hex values) and the Solarized console in `WorkflowControlCenter.tsx` (its own scheme, to be replaced when the admin pages are ported).

## Building a view

Views in the operator workspace are drawn as type over the backdrop, without cards. The pieces are in `frontend/components/editorial/`:

| Component | For |
|---|---|
| `PageBar`, `PageBarDivider` | The line a view opens with: title, selectors, actions |
| `InlineSelect` | A choice written into a line of text: TLD, period, comparison, a facet |
| `InlineSearch` | Search without a box |
| `MetricStat` | One figure, in three sizes (hero, co-hero, vital) |
| `Delta` | A change, sage when good and terracotta when not |
| `MoverRow` | A line of a movers list: holdings, share bar, movement |
| `EditorialTable` | A hairline table for a directory |
| `PinViewButton` | Save the view's address to the rail |
| `NotBuiltYet` | Placeholder for a figure the backend cannot supply yet |
| `DataRefusal` | What to show when figures could not be read |

They know nothing about a route or an endpoint, because the admin and registrar workspaces are to be ported onto the same set.

Three rules that go with them:

- **The view lives in the address.** `usePortfolioView` reads and writes `?tld=&period=&compare=`. Build every link between operator views with its `hrefFor`, so the period survives a drill-down and the way back.
- **A placeholder names what is missing.** Every `NotBuiltYet` takes an id from `frontend/lib/constants/notBuiltYet.ts`, the one list of what the backend still owes the interface.
- **A new type size is registered.** `cn()` has to be told about each `--text-*` size (`frontend/lib/utils.ts`), or it will drop the size when a colour follows it. A test checks the list against the theme.

## The Stitch project

Project "Registry Platform Design System", ID `3710785618252077842`. Screens are read with `npx @google/stitch get file <path> --project <id>`.

| Screen | Path in the project |
|---|---|
| Portfolio Overview, desktop | `screens/tld-analytics-desktop-borderless/TLDAnalyticsDesktopBorderless.html` |
| Portfolio Overview, mobile | `screens/tld-analytics-mobile-borderless/TLDAnalyticsMobileBorderless.html` |
| TLDs Directory, desktop | `screens/tlds-directory-desktop/TLDsDirectoryDesktop.html` |
| TLDs Directory, mobile | `screens/tlds-directory-mobile/TLDsDirectoryMobile.html` |
| Registrars Directory, desktop | `screens/registrars-directory-desktop/RegistrarsDirectoryDesktop.html` |
| Registrars Directory, mobile | `screens/registrars-directory-mobile/RegistrarsDirectoryMobile.html` |
| Invite landing and TLD preview | `screens/invite-tld-preview/InviteTLDPreview.html` |
| Invitation email | `html/ExplorePortfolioEmail.html` |

Each screen also exists with a `-light` suffix. The light and dark files are the same markup with and without `class="dark"` on `<html>`, so one implementation covers both.
