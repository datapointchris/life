# Vue 3 Frontend

The life frontend is a Vue 3 SPA with TypeScript, in `web/`. In production the web image's Caddy serves it and proxies the API's paths to the API, so the page and the API share one origin. In dev and test it is a Vite dev server, which proxies the same API paths, so the page and the API share one origin there too: `http://127.0.0.1:5173` in dev.

## Architecture

| Component | Technology | Purpose |
| --- | --- | --- |
| Framework | Vue 3.5+ | Component-based SPA |
| Language | TypeScript (strict mode) | Type safety |
| State | Pinia | Reactive store per feature |
| Routing | Vue Router | Client-side routing with lazy-loaded views |
| Build | Vite 7.x | Fast HMR in dev, optimized production builds |
| Styling | SCSS (ITCSS) | Global SCSS system in `web/src/assets/sass/` |
| HTTP | Axios | API calls, each traced as a client span that sends its traceparent |
| Logging | consola | Structured logging matching structlog format |
| Unit Tests | Vitest + Vue Test Utils | Store and component testing |
| E2E Tests | Playwright | Full-stack testing through the dev server's origin |

## Key Infrastructure Files

| File | Purpose |
| --- | --- |
| `web/src/utils/logger.ts` | consola-based structured logger (createLogger pattern) |
| `web/src/api/errors.ts` | ApiError class with status, detail, validationErrors, requestId |
| `web/src/api/client.ts` | Axios with a client span and `traceparent` per request, structured logging, WeakMap metadata |
| `web/src/utils/telemetry.ts` | OpenTelemetry: a trace per navigation and per later burst of requests, exported where the build set `VITE_OTEL_ENDPOINT` |
| `web/src/stores/countdowns.ts` | Reference implementation for Pinia store with error handling |
| `web/e2e/countdowns.spec.ts` | Reference E2E tests through the dev server's proxy |

## Development

### Running the Vue Frontend

The Vue service starts automatically with `./ops/lifeops dev start`. It runs as a Vite dev server on port 5173, published at `http://127.0.0.1:5173`, and proxies `/api/*`, `/.well-known/*` and `/health` to the API.

### Auth in Development

The dev server's proxy adds the `Life-Edge-Secret` header the production edge adds, from the `.env`'s `LIFE_EDGE_SECRET`, so every API request runs as the person. No login page or token management needed in dev.

### Auth in Production

Authelia ForwardAuth protects all app routes. The `life` CLI targets the same `ichrisbirch.com/api/v1` with an Authelia bearer token, which the edge carries past ForwardAuth.

## Testing

Three-layer strategy that catches TypeScript errors, logic bugs, and integration issues:

### Build Verification

```bash
npm run test:build   # vue-tsc + vite build
```

Catches: TypeScript errors, missing imports, dependencies missing in Docker.

### Unit Tests

```bash
npm run test:unit    # Vitest
npm run test:watch   # Watch mode
npm run test:ui      # Interactive UI
```

Catches: Store logic errors, error handling paths, API response parsing.

### E2E Tests

```bash
./ops/lifeops test e2e   # From the repo root: Playwright, inside this checkout's test stack
npm run test:e2e:ui     # Interactive UI, against the dev stack
```

Catches: proxy routing, auth header issues, real CRUD operations.

E2E tests drive the test stack's one origin, where the page calls `/api/v1` through the dev server's proxy, as production's page calls it through Caddy.

The `phone` Playwright project reruns the specs its `testMatch` names on a Pixel 7 profile, at phone size and with touch. A page meant to be used from a phone adds its spec there.

### All Tests

```bash
npm test             # Build check + unit tests
```

## Adding a New Page

1. Create Pinia store in `web/src/stores/` using `createLogger` and `ApiError`
2. Create Vue view in `web/src/views/`
3. Add route in `web/src/router.ts`
4. Add sidebar link in `web/src/components/sidebarLinks.ts`, to `allMainLinks` and `DEFAULT_SIDEBAR_ORDER`
5. Write unit tests in `web/src/stores/__tests__/`
6. Write E2E tests in `web/e2e/`
7. Run `npm test` and `./ops/lifeops test e2e` before considering the page done

## Phone Layout

One width separates a phone from everything else. `abstracts/_breakpoints.scss` holds it as `$phone-max-width` and wraps it in `@include breakpoints.phone`. `base/_base.scss` publishes the same value as the `--phone-max-width` CSS variable, and `usePhoneViewport()` reads that variable. So a stylesheet and a script switch at the same width, and changing the width is one edit.

Under that width the sidebar is off-canvas. It starts closed, closes on every navigation, and closes when its backdrop is tapped. It opens from the menu button in the phone bar, a sticky strip `App.vue` puts above every page. The button lives in that bar because a floating one sits over whatever scrolls beneath it, such as a list's check-off column.

The sidebar's link list is taller than most screens, so it scrolls on its own between the header and the footer, on a desktop as on a phone. A scroll container clips what overflows it, and a hovered link grows past the sidebar's edge. So the list reaches past that edge by `--link-pop-room` and lets the pointer through wherever it holds no link.

A page's own sticky header sets `top: var(--page-sticky-top)`. On a phone that value clears the phone bar, and elsewhere it clears only the notch.

The page reaches the screen edges, padded by the `env(safe-area-inset-*)` insets, because `index.html` sets `viewport-fit=cover` and a translucent status bar for the home-screen app. `public/manifest.webmanifest` and `public/icons/` make the site installable to a home screen. The manifest link carries `crossorigin="use-credentials"`. Without it the browser fetches the manifest with no cookies, and production answers a request with no session by redirecting to the login page.

A phone opens on `/today`. A visit that starts on `/` at phone width, or in the installed app, goes there, and the manifest's `start_url` is `/today` too. Only the first navigation is redirected, so the menu's Home link still reaches Home. A phone is used for quick work, so that page holds the quick actions and nothing to manage. Each list shows its head and links to the page holding the rest. An installed app has no reload control, so the page reloads its lists on every return, and a 60-second check follows the clock past midnight as `/habits` does. A mistaken tap is undone where it happened: a completed task or habit moves under Done today, and tapping it there puts it back. The other pages keep their desktop layouts and reach a phone through the shell alone, and the dashboard is desktop-only by design.

A control on a page built for the phone is at least `touch.$touch-target` (`abstracts/_touch.scss`) on each side. Its check-off circle is the `check-circle` mixin, which shows a faint check before the tap so the circle reads as a control. The `phone` Playwright project runs the specs of these pages at phone size, and the `/today` spec fails on a control under that size or a page wider than the screen. It also runs `shell.spec.ts`, which fails on a sidebar link that cannot be scrolled into view and on a phone that opens anywhere but Today.

## Themes

`web/src/composables/themes.json` is the one definition of life's look. A phone build takes its look from this file, never from a copy. A key renamed here breaks that build.

| Reader | What it reads |
| --- | --- |
| `useTheme.ts` | `themes`, `fonts`, the three defaults, each role's `cssVariable`, which a named theme overrides, and each role's formula, which `roleColor` gives the profile page's previews |
| `abstracts/_colors.scss` | `roles`, `fixedColors`, `grays`, `shades`, `shadowHighlights`, `defaultTheme` and `defaultAccentHue`, generating every color variable but the `--clr-gray-trans-*` set |
| `abstracts/_touch.scss` | `touchTargetPoints`, as `$touch-target` |
| `_fonts.scss` | each self-hosted font's `files`, generating its `@font-face` rules |
| `life/models/user.py` | each theme's and font's `id`, which `theme_color` and `font_family` must name, and the three defaults |

Sass reads the file through `web/sass-json-importer.ts`, which Vite registers in `vite.config.ts`. An `@use '<path>.json' as themes` loads the file as a module whose top-level keys are its variables, so `roles` reads as `themes.$roles`. Objects become maps, keyed by quoted strings, and arrays become lists.

A role is a formula rather than a color, so a hue theme and the person's accent hue work the same in every build:

```json
"secondary": { "cssVariable": "--clr-secondary", "lightness": 0.65, "chroma": 0.12, "hueSource": "accent", "hueTurn": 120 }
```

Its color is `oklch(lightness chroma hue)`, where the hue is the source's hue plus `hueTurn` degrees. The `base` hue is the color theme's `hue`. The `accent` hue is the person's `custom_accent_hue` preference, or `defaultAccentHue` where none is set. The stylesheet writes that hue as `var(--base-hue)` or `var(--accent-hue)`, which `useTheme.ts` sets on the page.

- **A fixed color** in `fixedColors` has a `hue` of its own, so no theme moves it.
- **A gray** in `grays` is `--clr-gray-<step>`, a neutral at its `lightness` percent. **A shade** in `shades` is `--clr-black-trans-<step>`, the near-black at its `lightness` percent with `alpha` as its opacity, which the raised and sunken surfaces cast. No theme moves either. Each step is a quoted key such as `"050"`, which the phone reads as a number.
- **A shadow highlight** in `shadowHighlights` is the role `fromRole` names, with `lightnessAdded` added to its lightness, its chroma times `chromaScale`, and `alpha` as its opacity.
- **A named theme** gives a fixed color, as hex, for each role in its `colors`. A role it leaves out, such as `accentDark`, keeps its formula at `defaultAccentHue`.
- **Random** is the color theme with the id `random` and no `hue`, and each open picks one of the other themes. Every reader knows it by that id, and the phone's build refuses any other color theme with no hue. The person's `custom_accent_hue` applies while their preferred theme's `type` is `color`, Random included. So a named theme that Random picks draws the roles it leaves out at the custom hue.
- **A named theme's `colors` are copied by hand** from the same theme's palette in `datapointchris/theme`, at `themes/<id>/theme.yml`. Nothing compares the copy with its source. Three ids differ there: `nord` is `nordic`, `everforest` is `everforest-dark-hard`, and `flexoki` is `flexoki-moon-black`.
- **`defaultTheme`, `defaultAccentHue` and `defaultFont`** are the preferences a person starts with. The API's defaults and the web app's fallbacks both read them.
- **A font's `files`** name each weight's two files in `web/public/fonts/`. The web app loads `webFile`, a WOFF2. `phoneFile` is a TTF or an OTF, because iOS registers no WOFF2. A Google font loads from Google on the web, so its `webFile` is null. `family` is the family name each `phoneFile` declares.
- **`touchTargetPoints`** is Apple's minimum touch target, in iOS points, which the web reads as CSS px.

## Pre-commit Hooks

The hooks in `.pre-commit-config.yaml` whose ids start with `vue-` gate Vue code quality. Each hook's `entry` is the command it runs, and its `files` pattern names the changes that trigger it. The patterns differ, so one change can trigger some of the hooks and not others.

## Bugs and Gotchas

Lessons learned during infrastructure setup:

- **Docker Alpine IPv6**: `wget` resolves `localhost` to `::1` but Node binds IPv4 only. Use `127.0.0.1` in health checks.
- **CORS with credentials**: `Access-Control-Allow-Headers: *` is NOT a wildcard when `credentials: true` (per spec). Must list headers explicitly.
- **consola log levels**: Inverted from Python (error=0, debug=4). The `levelName()` function in `logger.ts` handles this.
- **Named volumes vs host node_modules**: `npm install` on the host doesn't affect the container's named volume. Use `docker exec npm install` or add a `test:build` step.
