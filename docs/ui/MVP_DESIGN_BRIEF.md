# RSP Interface — MVP UI Design Brief

## 1. Product Vision & Portfolio-First Strategy
A unified interface between users and the **Registry Service Platform (RSP)**, organized into three role-based workspaces (**Registry Operator**, **Registrar**, **Admin**).

- **Portfolio-First Architecture:** Multi-string groups represent **23% of companies and 80% of applications**, supporting a portfolio-first landing experience while keeping a direct one-tap path to TLD detail for the **299 single-application companies**.
- **Pilot Qualification:** The **59 groups in the 2–5 TLD band** form the primary pilot pool, prioritizing operators (such as Namedesk) whose registration model makes net adds and registrar channel performance meaningful. (Brand-only 2-string applicants may prioritize deployment and usage over registrar sales.)

### Responsive Experience Model
- **Mobile-First (Quick Answers & Comparison):** Opens on a plain-language portfolio headline (*"Your portfolio added 85 domains in November."*) with two TLD rows underneath (`.pulse +120`, `.signal -35`). Tapping a TLD reveals registrations, deletions, and contributing registrars, with a clean return to the comparison.
- **Desktop (Side-by-Side Analytics):** Keeps **both TLDs permanently visible** beside the selected TLD's interactive trend chart, registrations/deletions breakdown, and contributing registrar table.

---

## 2. Visual Direction — Borderless Editorial over Atmospheric Flight Backdrops
- **Borderless Editorial Canvas:** Rather than boxed cards or heavy container chrome, typography, metrics, and hairline-divided tables float directly over a quiet, slow-drifting atmospheric backdrop (`bg_twilight_horizon_dark.jpg` in dark mode, `bg_sky_clouds_light.jpg` in light mode) with generous whitespace.
- **Whisper-Quiet Navigation:** Desktop uses a collapsible left rail (`WORKSPACE`, `VIEWS`, `PINNED`) with no borders or boxes; mobile uses compact inline headers and bottom navigation where appropriate.
- **Desaturated Natural Palette:** Twilight indigo-slate and mist-blue in dark mode; morning mist and slate-ocean in light mode; muted eucalyptus sage for growth and soft terracotta rose for decline.

---

## 3. MVP Scope & Latest Screens (Light & Dark Parity)
### Flow: "Explore your portfolio" Email & Invite → Portfolio Overview (with Fused TLD Detail) → Directories
1. **Invitation Email (`ExplorePortfolioEmail.html`):** Light atmospheric header, plain-language portfolio headline (*"Your portfolio added 85 domains in November."*), hairline-divided `.pulse` / `.signal` snapshot, and CTA into the cockpit.
2. **Invite Landing & TLD Preview (Mobile, Light & Dark):** Borderless mobile preview with inline `PERIOD` and `PINNED` filters, `TLD Top Movers`, and `Registrars Top Movers`, linking directly into the mobile Portfolio Overview.
3. **Portfolio Overview — Editorial Borderless (Desktop & Mobile, Light & Dark):**
   - **All TLDs Mode:** Shows portfolio-wide net adds, interactive trend chart, registrations vs. deletions breakdown, and contributing registrars.
   - **Single-TLD Mode (Fused TLD Detail):** Selecting a single TLD (`.pulse` or `.signal`) filters all overview metrics to that suffix and dynamically reveals TLD-specific configuration and indicators below—disappearing cleanly when returning to All TLDs.
4. **TLDs Directory (Desktop & Mobile, Light & Dark):** Searchable, facet-filtered (`Type`, `Status`, `DNS`) directory showing `30D NET`, whole-dollar `CREATE / RENEW` pricing (no `.00` decimals), `RENEWAL` rate, freshness indicator, and premium/campaign links.
5. **Registrars Directory (Desktop & Mobile, Light & Dark):** Searchable, facet-filtered (`TLD`, `Status`, `Standing`) directory showing `DOMAINS`, `30D NET ADDS`, `RENEWAL`, `STANDING`, `ACCREDITED TLDs`, `EPP CREDIT`, and `LAST EPP`.

### Concrete MVP Test
> *Can an operator spot the declining TLD inside a growing portfolio, explain what drove the decline, and return to the comparison without losing the period they selected?*

---

## 4. Core Design System Tokens (Summary)
- **Theme:** Borderless Editorial over Twilight Horizon (dark: `#0D141E`) and Sky Clouds (light: `#F8F9FF`).
- **Accents:** Mist-Blue / Slate-Ocean primary (`#AACBE1` / `#355668`), Eucalyptus Sage growth (`#A6CFBE` / `#406658`), Warm Sand caution (`#E2C197` / `#654E2C`), Soft Terracotta decline (`#FFB3B1` / `#974546`).
- **Typography:** `Mulish` (headlines), `Geist` (UI & body), `Geist Mono` (handles, tabular metrics).
- **Core Patterns:** Borderless Editorial Table, Inline Facet Popovers, Period Selector, Driver Summary, Fused TLD Config Indicators, State-Saving Pins.
- **Pins (Lightweight State Bookmarks):** Operators can pin any view with its active TLD and period filters (e.g., `.signal · Nov 2026`, `.pulse · 90 Days`) in the navigation rail or mobile header—switching back to a pin restores its exact filter state without the overhead of a full tab system.
