# GG Bond — web

React 19 + TypeScript 7 + Vite 8 (Rolldown) + Tailwind CSS v4 + **HeroUI v3** + TanStack (Router, Query, Table, Form,
Virtual) + zustand. Apple HIG design tokens. Everything below is a
**convention for feature agents** — read it together
with `AGENTS.md`, `MISTAKES.md` and `docs/FRONTEND.md` (verified library cheat sheet).

```bash
pnpm install
pnpm dev                 # http://localhost:5173, /api and /s/ → http://localhost:8080 (GGBOARD_API=… to override)
pnpm typecheck && pnpm lint && pnpm test && pnpm build && pnpm lh   # quality gates — all must pass
pnpm routes              # regenerate src/routeTree.gen.ts (typecheck/lint/test do it first)
pnpm test:watch          # vitest in watch mode
pnpm build               # vite build + scripts/prerender.mjs (public routes; needs Chrome, else skipped; PRERENDER=0 skips)
pnpm preview             # plain vite preview of dist/ (/api proxied to GGBOARD_API)
pnpm preview:mock        # serve dist/ like the Go server, with fixture API (demo login: any email/password)
pnpm lh                  # build, then Lighthouse desktop AND mobile on /, /login, /register, /forgot (asserts 100s)
LH_BASE=http://127.0.0.1:18090 pnpm lh:mobile           # same against a running Go binary (lh:desktop for desktop)
LH_BASE=… LH_TARGET=auth pnpm lh:desktop                 # signed-in /dashboard, /subscription (LH_USER/LH_PASSWORD)
BASE=http://127.0.0.1:18090 pnpm ui:smoke --axe          # crawl every page: console/network errors, i18n leaks, overflow, axe
                                                         # (--quick, --only=guest|user|admin, --shots=<dir>)
BASE=http://127.0.0.1:18090 pnpm ui:diff snapshot a.json # box + computed style of every element, and of the overlays it
pnpm ui:diff diff a.json b.json                          # can open; then compare two builds served from one panel
BASE=http://127.0.0.1:18090 node scripts/screenshots.mjs # README screenshots → ../docs/screenshots (no pnpm script;
                                                         # ONLY=<scene,…>; adds demo data: throwaway panel only)
pnpm format              # oxfmt (format:check = check only; CI runs it)
```

`prerender.mjs`, `ui-smoke.mjs`, `ui-diff.mjs` and `screenshots.mjs` drive the system Chrome through `puppeteer-core`
(`CHROME_PATH`; nothing is downloaded). All but the first sign in through the API with `USER_EMAIL`/`USER_PASSWORD` and
`ADMIN_EMAIL`/`ADMIN_PASSWORD` (accounts without 2FA, e.g. seeded by `scripts/e2e-full.sh` from the repo root;
`ui-diff.mjs` only needs the administrator and changes no data);
`lh-login.cjs` (the `LH_TARGET=auth` sign-in) uses `LH_USER`/`LH_PASSWORD`.

Dev-only mock backends (in-memory, fake data on example.com, never bundled): `pnpm exec vite --config
scripts/mock/vite.config.ts` (dev server + user-portal mock, `user-portal.ts`), or `node scripts/mock/server.ts` (admin
console mock on `:8787`) together with `GGBOARD_API=http://localhost:8787 pnpm dev`; `scripts/mock/commerce.ts` (shop,
orders, invite, tickets, content; `:8787`), `scripts/mock/mail-templates.ts` (admin e-mail templates, plugged into
`server.ts`) and `scripts/mock/admin-a.ts` (dashboard, users, plans, groups, nodes, routes;
`:8091`) are smaller area mocks, and `scripts/mock/fe-s.ts` (subscription profiles, node operations, age keys, access log,
token rotation, Telegram binding) is plugged into `user-portal.ts` and `admin-a.ts`. See their header comments.

## Layout

```text
src/
  main.tsx                 bootstrap: theme, <html lang>, `core` dictionary, router; takes over prerendered snapshots
  router.tsx               createRouter (preload on intent, default pending/error/404, 401 → /login,
                           403 mfa_setup_required → /profile?tab=security)
  routes/                  file-based routes (TanStack Router plugin → routeTree.gen.ts, generated + git-ignored)
    __root.tsx             tiny root: Suspense + lazy toast region + 404
    index.tsx              landing · -landing/ = its sections, `landing.css` and the script that fills the plans of the
                           snapshot ("-" = ignored by the generator)
    login.tsx register.tsx forgot.tsx · -login/MfaStep.tsx (TOTP / backup-code step)
    _user.tsx              pathless layout (signed in): /dashboard /shop /orders (?status=) /orders/$tradeNo
                           /subscription (?profile=<slug>) /invite /tickets (?status=) /tickets/$id /knowledge
                           /notices /profile (?tab=account|security|subscription)
    _admin.tsx             pathless layout (is_admin || is_staff) for /admin/* (/admin → dashboard or tickets)
    _admin/admin/*.tsx     dashboard users plans groups nodes routes orders coupons payments tickets notices
                           knowledge faq settings (?group=) mail-templates (?name=&locale=) rulesets system
                           (staff: users, tickets, notices, knowledge)
  features/<area>/         page bodies, dialogs and helpers per area (route files stay thin):
    dashboard/ shop/ orders/ invite/ tickets/ content/
    subscription/          SubscriptionPage + ProfileTabs (profiles), SubscribeCard, RuleBuilder, NodeOpsEditor
                           (+ nodeOps.ts live preview), PreviewPanel, AgeCard, AccessCard,
                           queries.ts (feature-local factories: profiles, age key, access log)
    security/              AccountPanel, ChangePasswordCard, TwoFactorCard, PasskeysCard, TelegramCard, api.ts,
                           webauthn.ts (`@simplewebauthn/browser`)
    admin/<page>/          one folder per admin page + shared/ (FormDrawer, permissions, queries, …);
                           payments/IconPicker, users/UserSubscriptionTab, settings/ (metadata-driven, below),
                           mail-templates/ (per-locale subject + Markdown body editor, live preview)
  lib/api/                 client.ts, types.ts, guest.ts, passport.ts, user.ts, admin.ts, queries.ts, index.ts
  lib/                     guards, format, toast, motion, theme, errors, authErrors, button, clipboard, cn,
                           publicData, queryClient, snapshot (prerender handover), validators,
                           ime (`isImeEnter`), announce (screen-reader announcements)
  hooks/                   useLiteForm, useFinishAuth, useCooldown, useCssVar, useMediaQuery, useScrollFade
  stores/                  auth.ts (token/user, `gg-auth`), ui.ts (theme/locale/sidebar, `gg-ui`), storage.ts
                           (`persistStore`: zustand-`persist`-compatible, ~1 KB lighter)
  i18n/                    index.ts + <locale>/<namespace>.json (zh-CN, en)
  components/              shared UI (see below)
  styles/                  index.css (entry: theme.css (Apple tokens) + utilities.css (@utility classes)),
                           app.css (signed-in component skin, imported by AppShell)
  shims/                   use-sync-external-store.ts (React 19 built-in, aliased in vite.config.ts)
  test/                    vitest setup + cross-feature tests (autofill, login/MFA, security, dashboard, effects,
                           subscription, subscription profiles / security, Telegram)
scripts/                   gen-routes.mjs, heroui-css.ts (per-component CSS), check-css-vars.mjs (build check),
                           preview.ts (prod-like preview + mock API), prerender.mjs, ui-smoke.mjs, ui-diff.mjs
                           (compare two builds), screenshots.mjs, lh-login.cjs, fixtures/, mock/
public/                    favicon.svg, apple-touch-icon.png, manifest.webmanifest, robots.txt
```

## Adding a page

1. Create the route file, e.g. `src/routes/_user/orders/index.tsx` (URL `/orders`) or
   `src/routes/_admin/admin/users.tsx` (URL `/admin/users`). The dev server/build regenerates `routeTree.gen.ts`.
2. Export **only** `Route` from a route file (anything else breaks code splitting). Put the page body and helpers in
   `src/features/<area>/` (or a `-something/` folder next to the route; the `-` prefix is ignored by the generator).
3. Wrap the body in `<PageShell title=… description=… actions=…>`; it renders the single `<h1>` and sets `document.title`.
4. Admin-only pages: `beforeLoad: requireAdmin`. Staff pages (users read-only, tickets, notices, knowledge): nothing extra.
5. Navigation entries live in `src/components/layout/nav.ts` (labels in `i18n/*/nav.json`; `staff: true` shows an
   admin entry to staff; `primary: true` puts it in the phone tab bar (max 4, the rest under "More"); admin entries take
   a sidebar `section`: `ops` 运营 / `content` 内容 / `system` 系统).

```tsx
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { PageShell } from '@/components/PageShell'
import { loadNamespaces, useT } from '@/i18n'
import { ordersQuery } from '@/lib/api/queries'

export const Route = createFileRoute('/_user/orders/')({
  validateSearch: (s: Record<string, unknown>) => ({ page: Number(s.page ?? 1) || 1 }),
  loaderDeps: ({ search: { page } }) => ({ page }),
  // `context.queryClient` exists in every _user/_admin child (the layouts put it there).
  // Loaders stay in the entry chunk: import the query factories lazily (see "Performance rules").
  loader: async ({ context, deps }) => {
    const q = await import('@/lib/api/queries')
    return Promise.all([
      context.queryClient.query({ ...q.ordersQuery(deps), staleTime: 'static' }),
      loadNamespaces(['orders']),
    ])
  },
  component: OrdersPage,
})

function OrdersPage() {
  const t = useT(['orders', 'common'])
  const { page } = Route.useSearch()
  const { data } = useQuery(ordersQuery({ page }))
  return <PageShell title={t('title')}>{/* … */}</PageShell>
}
```

## Data: API + React Query

- **Never call `fetch` directly.** Endpoint functions for every route the SPA uses live in `src/lib/api/{guest,passport,user,admin}.ts`
  (2FA/passkey calls included; `src/features/security/webauthn.ts` wraps `@simplewebauthn/browser`):
  `import { userApi, adminApi } from '@/lib/api'` → `userApi.orders({ page })`, `adminApi.updateUser(id, patch)`.
- The client (`lib/api/client.ts`) unwraps `{data}` → `T` and `{data,total}` → `Page<T> = { items, total }`, adds
  `Authorization: Bearer` and `Accept-Language`, times out after 15 s and throws
  `ApiError { status, code, message, errors, retryAfter, fieldError(f) }` (`retryAfter` = the 429 `Retry-After` seconds).
  A 401 on an authenticated call clears the session and redirects to `/login?redirect=…` (`keepSession: true` opts out,
  e.g. a failed WebAuthn check); a 403 `mfa_setup_required` (admin/staff without 2FA) sends the user to
  `/profile?tab=security`.
- Types for every object are in `src/lib/api/types.ts` (money = cents, traffic = bytes, `Plan.transfer_enable` = GB).
- Reads: use (or add) a `xxxQuery()` factory in `src/lib/api/queries.ts` — `queryOptions` + `qk` key + forwarded `signal`.
  Feature-only endpoints may keep their factories next to the feature (`features/subscription/queries.ts`,
  `features/security/api.ts`) with keys under the `qk.user.*` prefixes, so the shared invalidations still reach them.
- Optional endpoints: the subscription page falls back to the single-profile page when `GET /user/rule-profiles` answers
  404, and `TelegramCard` hides itself on a 404 from `GET /user/telegram` (older backends keep working).
- Writes: `useMutation` → on success `queryClient.invalidateQueries({ queryKey: qk.user.orders() })` (or `qk.admin.all`).
- The cache follows the session (`bindSessionCache` in `lib/queryClient.ts`): every token change (login, logout, 401
  eviction, another tab) cancels in-flight reads and drops all queries and mutations except the public `qk.guest.*`
  keys, so the next account never sees the previous one's data. Don't `queryClient.clear()` at call sites; keep
  account-independent `/guest/*` reads under `['guest', …]` and everything else under `user`/`admin` keys.
- TanStack Query 5.10x deprecates `ensureQueryData/fetchQuery/prefetchQuery` → use `queryClient.query(o)`
  (`{ ...o, staleTime: 'static' }` = ensure).
- **React Query only exists inside the `_user` / `_admin` areas** (lazy-loaded by `withQueryClient` in the layout
  `beforeLoad`, provided by `AppShell`). The public pages (landing/auth) use `lib/publicData.ts` + route loaders to stay
  inside the first-load budget — don't add `useQuery` there.

## Lists: `DataTable`

```tsx
import { createDataTableColumns, DataTable } from '@/components/data-table'
const col = createDataTableColumns<AdminUser>()          // module scope = stable reference
const columns = col.columns([
  col.accessor('email', { header: '邮箱', meta: { isPrimary: true } }),
  col.accessor('balance', { header: '余额', meta: { align: 'end' }, cell: (c) => <Money cents={c.getValue()} /> }),
])

<DataTable aria-label="用户" columns={columns}
  data={q.data?.items} total={q.data?.total} isLoading={q.isPending} isFetching={q.isFetching}
  page={search.page} pageSize={search.page_size} onPageChange={(page) => navigate({ search: (s) => ({ ...s, page }) })}
  sort={search.sort} onSortChange={(sort) => navigate({ search: (s) => ({ ...s, sort, page: 1 }) })}
  getRowId={(u) => String(u.id)} rowActions={(u) => <UserActions user={u} />} />
```

TanStack Table v9 (`useTable` + `tableFeatures({ rowSortingFeature, rowPaginationFeature })`, manual/server mode) rendered
with HeroUI `Table` (sortable headers, `renderEmptyState`, `Pagination` footer). Below `md` it renders a card list
(`meta.isPrimary` = card title, `meta.hideOnMobile`, `meta.label`, or pass `renderCard`). Skeleton rows while
`isLoading`, dimmed rows while `isFetching`. Keep page/sort/filters in the URL search params.

## Forms

Authenticated pages: **TanStack Form + HeroUI fields** via `useAppForm` (`@/components/form`):

```tsx
const form = useAppForm({ defaultValues: { email: '' }, onSubmit: async ({ value, formApi }) => {
  try { await adminApi.createUser(value) } catch (e) { setFormError(submitError(formApi, e)) }   // field errors → fields
} })
<form noValidate onSubmit={(e) => { e.preventDefault(); void form.handleSubmit() }}>
  <FormError message={formError} />
  <form.AppField name="email" validators={{ onBlur: ({ value }) => validateEmail(value) }}>
    {(f) => <f.TextField label="邮箱" type="email" autoComplete="email" isRequired />}
  </form.AppField>
  <form.AppForm><form.SubmitButton>保存</form.SubmitButton></form.AppForm>
</form>
```

Field components: `TextField` (types, `startContent`/`endContent`), `TextAreaField`, `NumberField` (plain numeric input,
no steppers: `unit="GB"` / `prefix="¥"` adornments, money as decimal units with `minimumFractionDigits: 2` — never cents),
`SelectField` (`options: {value,label,description?}[]`), `SwitchField` (Settings-style row: title + caption left, switch
right; `layout="inline"` for the old look), `TagsField` (string lists as chips). All render a visible 13 px label,
`name`/`id`, `isInvalid` + 13 px error text; server errors (`applyServerErrors`/`submitError`) clear as soon as the field
changes. `useAppForm` scrolls to and focuses the first invalid field after a failed submit (and after server field
errors) — never stealing focus the user already moved. Long forms: `<SaveBar dirty saving …/>`
(`@/components/form/SaveBar`, sticky glass capsule above the tab bar). Admin forms with runtime-defined fields use the
controlled twins in `features/admin/settings/inputs/Controlled.tsx` (same props, `unit`/`prefix` too).

Token field: `<TagInput label value onChange normalize? validate? suggestions?/>` (`@/components/form/TagInput`) —
Enter / comma / semicolon adds, paste splits a list, Backspace selects then removes the last chip, chips have remove
buttons, `suggestions` render as "+ item" chips. Fixed option sets (e.g. `telegram_events`) use `<ChipSelect>`
(`@/components/form/ChipSelect`, toggle chips with `aria-pressed`).

Admin settings (`features/admin/settings`): metadata-driven (`GET /admin/settings` `groups`, `settingsMeta.ts`), laid
out by `layout.ts` — a sidebar with an icon per group (a chip strip on phones; the group is `?group=` in the URL), titled
sections in display order, dependent keys nested under their switch/select and hidden while it is off, units per key.
Unknown keys and groups still render (trailing section / generic group), so backend additions never disappear. One
`<SaveBar>` for all groups (drafts survive switching groups; leaving with unsaved changes asks first). Inputs:
`SettingField.tsx` picks `SecretInput` (reveal / copy), `ComboInput` (free text + suggestions), `TagListInput`,
`ChipSelect` (`telegram_events`) or `UrlListEditor` (`subscribe_url`); group extras: test mail (`TestMailDialog.tsx`),
node backend snippets filled with `app_url` + `server_token` (`ServerSnippets.tsx`), Telegram test / webhook
(`TelegramActions.tsx`); the email group links to the e-mail templates page.

E-mail templates (`features/admin/mail-templates`, `/admin/mail-templates?name=&locale=`): template list (state per
locale) + `SegmentedControl` for the locale (`optimistic={!dirty}`: a pick may be refused by the unsaved-changes confirm),
subject + `MarkdownEditor` whose `snippets` are the template's `{{variables}}` (`required` → red `*`, `ariaLabel` says
so), a debounced (400 ms) server preview (`POST …/preview`) in a `sandbox=""` `srcdoc` iframe with unknown / missing
placeholder chips, `SaveBar`, reset (`confirm()` + DELETE) and a lazy test-mail dialog. One draft at a time: switching
template / locale or leaving with unsaved edits asks first.

Home page questions (`features/admin/faq`, `/admin/faq`, administrators only): a part of `landing_content` plus the `faq`
entry of `landing_sections` (`docs/BRANDING.md` §3). Shares the list, text field and language tabs of the appearance
editors. Saving reads the settings again and changes only the edited questions in them; a list equal to the built-in one is
not stored.

Public auth pages use `NativeField` / `NativeButton` + `useLiteForm` instead (HeroUI's CSS classes on native elements, no
React Aria JS) — see "Performance".

## Feedback

- Toast: `import { toast } from '@/lib/toast'` → `toast(msg)`, `toast.success(msg)`, `toast.error(errorMessage(e))`
  (`danger` = alias), `toast.info`, `toast.warning`, `toast.promise(p, {loading, success, error})`, `toast.dismiss(id)`;
  options `{ description, timeout (ms, 0 = sticky), id }`. Own renderer (no HeroUI toast): Apple capsules (14 px radius,
  thick material + hairline + soft shadow, status symbol, 15 px medium text), spring in from the top on desktop / from
  the bottom above the tab bar on phones, 3.2–4 s auto-dismiss (paused on hover/focus/hidden tab), max 3 (a repeated
  message refreshes instead of stacking), dismiss button + Esc, reduced-motion → fade. The store is a
  ~1 KB module in the entry; `components/feedback/ToastHost.tsx` (+ `toast.css`) loads lazily. **Never** import
  `toast` from `@heroui/react`. Accessibility: the stack is a child of `<body>` marked `data-react-aria-top-layer`,
  so a toast raised while a HeroUI modal is open is not made inert with the page. A toast is announced once through
  `announce()` (`lib/announce.ts`: `document.ariaNotify()`, else the polite live region `<LiveRegion>` that the root
  route renders from the start), not by being a live region itself. Dismissing a focused toast hands focus to the
  next one, or back to where it came from. Use `announce(text)` for any other result that appears without a toast.
- Confirm: `if (await confirm({ title, description, tone: 'danger' })) …` (`@/components/feedback/confirm`), or the
  controlled `<ConfirmDialog isOpen onOpenChange onConfirm={() => mutation.mutateAsync()} />` (pending state, keeps open on error).
- `errorMessage(e)` (`@/lib/errors`) → localized text for transport errors, server text for business errors
  (`validation_failed`, `conflict`, `forbidden`, `payment_failed`, `rate_limited`). The client sends the UI locale as
  `Accept-Language` and the server answers in it (`internal/httpx/i18n.go`), so never show a server message that the
  request did not localize, and add a Chinese translation to `internal/httpx/messages_zh.go` with every new server
  message (a Go test enforces it).

## Shared components (`src/components`)

`PageShell` (Large Title 34/700 + 15 px subtitle, 1120 px max width, 32 px between sections), `Section` (titled group +
caption + card), `EmptyState` (ContentUnavailableView style — also for empty tables: `emptyState={<EmptyState size="sm" icon={…} title={…} />}`), `SegmentedControl` / `SegmentedTabs` (below), `LoadingPage`/`Spinner`, `ErrorBoundary`, `RouteError`
(+ lazy `RouteErrorPage`), `NotFound` (+ lazy `NotFoundPage`), `FormError`, `FirstCommit` (prerender handover, used by
`main.tsx`), `StatCard` (symbol badge + label, large tabular value; numbers count up after idle), `TrafficBar` and
`TrafficRing` (ARIA meters), `Money`/`Traffic`/`DateTime` (`Formatters.tsx`, Intl based; raw functions in `lib/format.ts`),
`CopyButton` (+ `lib/clipboard.ts`), `QRCode` (lazy `qrcode`, SVG), `Markdown` (lazy `marked` + `dompurify`),
`ThemeToggle`, `LocaleToggle`, `Logo`, `Captcha` (Turnstile / reCAPTCHA / hCaptcha script loaded only when enabled; the
backend CSP must allow the provider when it is on; `LazyCaptcha` defers it), `AriaProviders` (React Aria router + locale, rendered by
`AppShell`), `data-table/`, `form/`, `layout/` (AppShell, AuthLayout, nav), `charts/` (SVG line/bar/sparkline),
`editor/` (`MarkdownEditor`: textarea + formatting toolbar, write / preview segments, lazy preview; `markdownEdit.ts`),
`native/` (`NativeField`, `NativeButton`), `icons/inline.tsx` (inline SVG icons for the public pages), `icons/payments/` (below),
`auth/EmailCodeButton`, `feedback/` (`ToastHost`/`ToastMount`, `ConfirmDialog`/`ConfirmHost`, `ModalClose`,
`DrawerClose`, `OverlayPresence` + `useOverlayOpen`). A dialog or drawer that is mounted only while something is selected
goes through `<OverlayPresence value={selected}>{(shown, isOpen) => …}</OverlayPresence>`: unmounting it on close cuts
its exit animation (MISTAKES #331).
`effects/` — globe, lattice, flow, reveal, tilt, dock, magnet (landing page), `RollingNumber` (plan prices), CountUp
(`StatCard`): original canvas / Web Animations / spring effects written for this GPL-3.0 project, **no React Bits source**
(MIT + Commons Clause is not GPL-compatible). They are mounted through `useEnhance` on markup that is complete without
them; rules in `docs/FRONTEND.md` §11.

## Landing page (`routes/index.tsx`, `routes/-landing/`)

- `landing.sections` of the site config decides which sections appear and in which order (`sectionsOf`), `landing.hero_effect`
  the background, `landing.content[locale]` the texts; anything unset comes from the `landing` dictionary
  (`landingText`, `content.ts`). The appearance editor reads the same dictionary (`content.*`, `features.<id>`, `faq.<id>`)
  and repeats the ids of the built-in cards and questions in `features/admin/settings/appearance/builtIn.ts`: change both.
- Built-in texts must be true for every operator: no numbers of users or nodes, no uptime, no prices, no testimonials.
- Config and plans come with the page: the Go server writes them into `<script type="application/json" id="gg-data">`
  (`docs/BRANDING.md` §5), `lib/bootData.ts` reads it, `lib/publicData.ts` falls back to the two requests. `pnpm preview`
  and the prerender runs write the same block from the fixtures.
- **Plans are on the page before the app is.** The snapshot has three blank cards. `assets/fill-plans-*.js`
  (`-landing/fillPlans.ts`, built by `scripts/prerender.mjs`, about 2.5 kB of Brotli, linked only in `/index.html`)
  fills them from `gg-data` right after the first paint. It clones the blank card and writes the texts of `cardText()`
  (`prices.ts`), the same function the React cards use; `landing.test.tsx` compares the two results tag by tag. Change
  the card in `Plans.tsx` and both follow; a new part needs a `data-fill` name.
- Hero texts that the server may replace carry `data-slot` and contain only text. Nothing may stand between the header's
  logo mark and the site name.
- `landing.css` belongs to this route and stays out of the entry stylesheet. Accent colours are tokens (`--tint`,
  `--label-blue`), so the presets of `styles/brand.css` apply everywhere, canvases included.

## Payment icons (`@/components/icons/payments`)

`Payment.icon` is a free string (docs/API.md "Payment icons"): `''` (neutral fallback glyph), `preset:<id>` (built-in
mark), an image URL / same-origin `/path` / `data:image/…`, or one emoji. `<PaymentIcon icon={p.icon} size={20|24|32|40} />`
renders any of them (decorative, `aria-hidden`; unknown presets, invalid values and images that fail to load show the
fallback glyph). `presets.ts` holds the registry `PAYMENT_ICON_PRESETS` (ids `alipay wechat stripe card paypal crypto btc
usdt eth bank qrcode wallet epay epusdt btcpay coinbase`, names per locale, `defaultFor` gateways), `parsePaymentIcon`,
`isValidPaymentIcon` (mirrors the backend's `validPaymentIcon`) and `presetForGateway`; `glyphs.tsx` the original SVG
marks. Used by the checkout `PaymentPicker` and the admin payments page, whose `IconPicker` (preset grid + "custom URL")
stores `preset:<id>`; a new payment starts with the gateway's suggestion (`features/admin/payments/gateways.ts`
`defaultIconPreset`: from the EPay `type`, Stripe `payment_methods` or Epusdt `currency_type`, else `defaultFor`). Image
URLs should be `https://` or same-origin: the CSP allows `img-src 'self' data: https:`, so an `http://` icon on another
host (accepted by the API) is blocked and falls back to the glyph. The `chrome` vendor group matches only `icons/inline.`, so these marks stay with
the payments / order chunks — keep it that way (MISTAKES #143).

## Segmented control and tabs (`@/components/SegmentedControl`)

One iOS segmented control for **every** filter, mode switch and content tab — never HeroUI `Tabs` or a raw
`ToggleButtonGroup` for this (they stretch to the container and use a different pill).

```tsx
import { SegmentedControl, SegmentedTabs } from '@/components/SegmentedControl'

// Filter / mode switch → role=radiogroup (React Aria ToggleButtonGroup): one tab stop, ←/→/↑/↓ move AND select
// (wrapping, disabled items skipped), Home/End. Keep the value in the URL where it filters a list.
<SegmentedControl aria-label="订单状态" value={tab} onChange={(v) => navigate({ search: … })}
  items={[{ id: 'all', label: '全部' }, { id: '0', label: '待支付', count: 2 }, { id: '1', label: '开通中' }]} />
<SegmentedControl label="排序" size="sm" value={sort} onChange={setSort} items={…} />   // visible 13 px label

// Real content tabs → role=tablist + tabpanel (React Aria Tabs, automatic activation). Same look.
<SegmentedTabs value={tab} onChange={setTab}>
  <SegmentedTabs.List aria-label="个人中心" items={[{ id: 'account', label: '账户' }, …]} />
  <SegmentedTabs.Panel id="account">…</SegmentedTabs.Panel>   {/* shouldForceMount + data-[inert=true]:hidden ok */}
</SegmentedTabs>
```

- Items: `{ id, label, textValue?, icon?, count?, countTone?: 'accent', adornment?, isDisabled? }` (`count` = capsule,
  `accent` = tinted "needs attention"; `adornment` = status dot etc.). `size`: `md` 32 px segments (default), `sm` 28 px.
- Look (`app.css` `.gg-segmented*`, tokens `--segment`, `--segment-track`, `--segment-divider`, `--segment-shadow`): hug
  content (never stretched), 2 px inset track, 9 px radius, 13 px semibold labels, one white (dark `#636366`) pill that
  slides to the selection (CSS transform, measured; reduced motion → jump), hairline dividers that fade next to the
  pill / a hovered segment, pressed segment dims, pressed pill shrinks to 0.96. Too wide → it scrolls inside an
  edge-faded container and keeps the selection in view. The fades are `.gg-scroll-fade` + `useScrollFade(ref)`
  (also on the settings and mail-template chip strips): a CSS scroll-driven animation moves them, and browsers
  without one get `data-fade-start` / `data-fade-end` from a passive scroll listener.
- Picks show at once even when the owner commits later (router search params): the control keeps the pick for up to
  2 s while `value` is still the old one. `SegmentedTabs optimistic={false}` when the owner may refuse/confirm first or
  renders only the committed panel (subscription profiles).
- Tests: single selection = `getByRole('radio', { name })`; tabs = `getByRole('tab')`. No `getAnimations` stub needed.
- Where: `SegmentedControl` filters the user's orders / tickets (`?status=`), knowledge languages, admin orders and users
  (status), the admin ticket view, dashboard trend metric / range, node stats range, system log level, node operations
  (emoji, sort), the shop's billing periods and the Markdown editor's write / preview; `SegmentedTabs` holds the profile
  page (`?tab=`), subscription profiles and each profile's editors (rules / nodes / preview), the admin node / plan
  sheets, the user drawer, rule sets and the server snippets. HeroUI `Tabs` is no longer used anywhere; multi-select chip
  groups (node operations) stay HeroUI `ToggleButtonGroup` (`selectionMode="multiple"`, role `button`) or `ChipSelect`.
- Dialogs opened from inside a segmented area render **outside** `SegmentedTabs` (React events from the portal bubble
  through the React tree into the tab list's handlers; `ProfileTabs.tsx`, MISTAKES #126).

## i18n

- Dictionaries: `src/i18n/<locale>/<namespace>.json` (nested keys, `{param}` interpolation, `key_one/_other` plurals).
  Every locale must have the same keys (unit test). Default `zh-CN`, fallback `en`.
- Namespaces (22, same files in `zh-CN/` and `en/`): `core` (always loaded: app name, a11y, theme, locale, errors),
  `common` (UI kit, loaded by the shells), `nav`, `auth` (login / register / forgot), `landing`; user area `dashboard`,
  `shop`, `orders`, `subscription` (profiles, node operations, age, access log), `invite`, `tickets`, `content`
  (knowledge, notices), `security` (profile, 2FA, passkeys, Telegram); admin `admin-stats`, `admin-users`,
  `admin-plans`, `admin-nodes` (nodes, groups, routes), `admin-orders` (orders, coupons), `admin-payments`,
  `admin-support` (tickets, notices, knowledge, Markdown editor), `admin-settings` (settings, rule sets, shared admin
  strings), `admin-system`. Add one per new feature.
- `const t = useT(['orders', 'common'])` — suspends until loaded; `t('title')`, `t('common:actions.save')`.
  Preload in the route loader: `loadNamespaces(['orders'])`. Outside React: `t('core', 'errors.network')`.
- Dictionaries load through `import.meta.glob`; when a new JSON file is invisible in Vitest, clear
  `node_modules/.vitest-cache` (MISTAKES #67). Plural keys (`_one`/`_other`) must exist in both locales.

## Design tokens (Apple HIG → HeroUI → Tailwind)

| use                  | classes / variables                                                                                                                                                                                                                                                                                                                                                               |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| page / card / nested | `bg-canvas` (systemGroupedBackground), `bg-elevated` / `surface-card` (card + radius + shadow), `bg-elevated-secondary`, `inset-group`                                                                                                                                                                                                                                            |
| text                 | `text-label`, `text-label-secondary` (AA-safe 80 %), `text-label-tertiary`, `text-label-blue/green/orange/red` (HIG increased-contrast, for text)                                                                                                                                                                                                                                 |
| raw system colors    | `bg-system-blue` … `text-system-gray-6` — **icons, dots, progress only** (they fail 4.5:1 as text)                                                                                                                                                                                                                                                                                |
| fills / lines        | `bg-fill-primary/-secondary/-tertiary/-quaternary`, `border-hairline`, `hairline-t/-b`, `glass glass-border-b` (frosted bars)                                                                                                                                                                                                                                                     |
| type                 | `text-large-title`, `text-title1/2/3`, `text-headline`, `text-body`, `text-callout`, `text-subhead`, `text-footnote`, `text-caption`, `text-caption2`                                                                                                                                                                                                                             |
| radii / motion       | `rounded-card` 20 px, `rounded-button` 12 px, `rounded-input` 10 px, `ease-apple-out`, `animate-enter` (not on LCP elements)                                                                                                                                                                                                                                                      |
| micro-interactions   | `pressable` (tappable cards/rows: 0.98 press), `shimmer` (skeleton placeholders), `--ease-spring` (sheets), `gg-swap-icon` (two stacked icons trade places on `data-on`), `gg-appear` + `useAppearAfterMount` (items added after first paint rise in), `gg-clamp` (10 rem preview that opens by height), `<details>` open by height — app.css only                                |
| reduced motion       | decided per rule, never by a global reset: movement / scale / rotation inside `@media (prefers-reduced-motion: no-preference)` (Tailwind `motion-safe:`, not a transition cancelled with `motion-reduce:`), colour and opacity transitions stay, spinners slow to 6 s (`--spin-duration`; in markup `animate-[gg-spin_var(--spin-duration)_linear_infinite]`, not `animate-spin`) |
| layout               | `max-w-page` (1120 px), `surface-card` (20 px radius, hairline + soft shadow), `inset-group` / `separated` (hairline rows; `[--separator-inset:20px]`)                                                                                                                                                                                                                            |
| controls             | `--field-h` 44 → 38 px (≥ md), `--field-fs` 17 → 15 px, `field-affix(--start)` units, `bg-selection` (tinted pill), `--material-thick` (toasts)                                                                                                                                                                                                                                   |
| HeroUI               | `bg-background`, `bg-surface`, `text-muted`, `bg-accent` (= `--tint` #006EF8, white text 4.58:1), `text-danger` … all mapped to the tokens above                                                                                                                                                                                                                                  |

Component skin (`styles/theme.css` global part + `styles/app.css`, which `AppShell` imports so public pages never load it),
all in the `gg-overrides` layer after HeroUI's `components` layer:

- **Buttons — four roles**: `primary` (filled tint), `secondary` (`--fill-secondary` grey, label text), `tertiary`
  (plain tint text), `danger` (red); `ghost` for chrome icons. 44/38 px (sm 36/32, lg 50/44), 17/15 px semibold, icon-only
  36 px; pressed = 0.98 scale + dim; disabled 40 %; every `isPending`/`pending` button gets an inline spinner.
- **Fields**: fill style (`--fill-tertiary`), 10 px radius, 2 px tint focus ring, placeholder `--label-tertiary`,
  invalid = red tint + ring; labels 13 px semibold, helper/error 13 px.
- **Switches** iOS proportions + systemGreen; **segments/tabs** `SegmentedControl` / `SegmentedTabs` (above); **menus/selects** 14 px popovers with grey
  highlight; **tables** hairline rows, no zebra/dividers, sticky header inside a scroll view (`gg-table`), end-aligned
  numbers tabular; **dialogs** 20 px radius, Title3 headings, bottom sheets with a grabber on phones (`FormDrawer`:
  floating inspector on desktop, `Drawer.Handle` sheet on phones); **chips** capsules; **avatars** Contacts-style
  monogram gradient; lucide icons at 1.75 stroke.
- Navigation: sidebar 15 px items / 20 px icons, tinted pill for the active item, admin sections (`nav.ts` `section`:
  运营 / 内容 / 系统), collapsible; glass top bar; phone tab bar (`data-tabbar`, 50 px + safe area).

No hex colors in components. Dark mode follows the OS; `useUiStore().setTheme('light'|'dark'|'system')` forces it via
`<html data-theme>`; `dark:` utilities honour both. Links that look like buttons: `buttonClass({ variant, size })`.

## Performance rules (AGENTS §6)

- **First-load budget: ≤ 120 KB gzip JS** for landing/login. Every JS file a page loads counts: boot script,
  entry and preload list. Measured that way on 2026-12-21 (gzip sizes of `dist/`) the pages are over it: `/` 137.2 kB
  (120.2 kB as Brotli, which is what browsers get), `/login` 130.0, `/register` 128.3, `/forgot` 127.4.
  Earlier figures here (112–115 kB) left out the entry chunk (12.9 kB); counted in full, `/` was 127.6 kB before the
  landing page got its routing diagram, period switch and step player. The public pages are prerendered and `/` has its
  plans before the app loads, so this JS gates neither the first paint nor the plans. The signed-in skin (`app.css`,
  incl. the segmented control) never loads on them.
  Fixed cost: React 19 (67 KB) + TanStack Router (27 KB). Check with `pnpm build` (sum the chunks a page loads).
- Public pages use native elements with HeroUI CSS classes (`NativeButton`, `NativeField`, `buttonClass`, inline icons in
  `components/icons/inline.tsx`) and no React Query; HeroUI React components, React Aria, lucide and React Query load with
  the authenticated shells.
- HeroUI CSS is per component (`scripts/heroui-css.ts` attaches each component's stylesheet to its JS module); in a
  native element use `import 'heroui-css:button'`. The entry (global) CSS stays ≈ 16–17 KB gzip (16.5 kB on 2026-12-21).
- **The entry CSS has to fit the first TCP round trip.** A new connection delivers about 14.6 kB (10 segments) before it
  waits for an acknowledgement, so a render-blocking response of 14.7 kB costs one more round trip than one of 14.5 kB:
  150 ms of FCP and LCP on Lighthouse's slow 4G. With its headers the entry CSS is 14.2 kB on the wire (13,694 B of
  Brotli on 2026-12-21), so it has about 400 B to spare. Anything only signed-in pages use belongs in `app.css` or with
  its component, and the landing page's own rules in `routes/-landing/landing.css`, not in `styles/index.css`. Check a
  change with `ls -l dist/assets/index-*.css.br`, and compare the metrics with the previous build, not only the score
  (MISTAKES #308, #313).
- Each HeroUI component stylesheet is its own Tailwind build, and Tailwind writes a theme variable only into the build
  that uses it. `scripts/heroui-css.ts` therefore gives every component the theme variables it reads with a bare
  `var()`, and keeps HeroUI's overlay keyframes out of the entry CSS (`docs/FRONTEND.md` §2, Mechanics). `pnpm build`
  runs `scripts/check-css-vars.mjs`, which fails when the built CSS reads a variable that nothing defines.
- Route-level code splitting is automatic; lazy-load anything heavy (charts, editors, Markdown, QR, effects) and start
  animations after idle (`useAnimationsReady`, `useEnhance`). Give async content a fixed-size placeholder (CLS 0).
- Vendor groups (`vite.config.ts` → `rolldownOptions.output.codeSplitting.groups`): `react`, `tanstack`, `tanstack-query`,
  `heroui` (entries-aware), plus app groups `app`, `queries`, `chrome`, `auth-kit`. Groups match **paths**: a new file in a
  matched folder joins that chunk (MISTAKES #143) — grep the groups before adding files next to grouped ones. **No new
  dependency without need** — check the bundle impact.
- Lighthouse: `pnpm lh` asserts 100/100/100/100 on `/`, `/login`, `/register`, `/forgot` with the desktop AND the mobile
  preset (served like the Go server: prerendered pages, brotli + immutable assets, fixture API).
- Prerendering (`scripts/prerender.mjs`, part of `pnpm build`): headless Chrome renders each public route once
  (`window.__GG_PRERENDER__`: main.tsx waits for the route and hands over the first committed markup) and writes
  `dist/<route>/index.html`; the plain shell becomes `dist/spa.html` (deep links). Snapshot pages load only CSS and
  `assets/boot-*.js`, which imports the app after the snapshot's LCP entry — Lighthouse's simulation counts every
  request started before the first paint, and React replacing nodes before Chrome reports them moves LCP to the swap.
  The boot script is a blocking classic script (no inline script: the CSP is `script-src 'self'`): before the first
  paint it sets `<html data-session="member">` for a live session and `<html data-theme>` for a forced light or dark
  theme (`scripts/session-mark.mjs`). The shell gets the theme part as `assets/theme-*.js`, also when prerendering is
  skipped, because the entry is a module script and runs after the first paint.
  The client never hydrates (a client snapshot has client `useId`s): it renders the complete route in its first commit
  (`router.load()` first), carries typed values over (`lib/snapshot.ts`) and replaces the snapshot in one frame.
  Rules: keep the first commit of a public route free of Suspense fallbacks and data that differs from a fresh install
  (the fixture `scripts/fixtures/guest-config.json` = backend defaults); anything visible in the first phone viewport
  must be in the route chunk (a lazily revealed block becomes a later LCP candidate).
  The first paint of `/` is the hero alone: on a fresh visit the boot script sets `data-first-frame` until the first
  contentful paint is reported, then lets the sections below follow, one per frame (`landing.css`), or all at once on a
  key, pointer press, wheel or scroll. Not after a reload, a step back or with a `#section` in the URL, which may start further down. The hold is
  `display: none`: Chrome counts the end of `content-visibility: hidden` as a layout shift of the whole viewport.
  A snapshot without a form is replaced in a transition (`main.tsx`), so the render is split into short tasks; one with
  a form is replaced at once, because keystrokes typed in between would be lost.
  The snapshot is taken signed out, so anything in that first commit that depends on the session goes through
  `BySession` (`routes/-landing/BySession.tsx`), which prerenders both variants; `theme.css` shows the one matching `data-session`.
- Route loaders and route-option code stay in the entry chunk: import query factories / API modules lazily there and
  never import the `@/lib/api` barrel in a route file (the code splitter leaves a bare import behind → React Query in
  every page). Check `grep -o 'import"./[^"]*"' dist/assets/index-*.js` after adding a loader.

## Assumptions about the backend

- Admin "login as" URL is `<app_url>/login?token=<one-time token>` (`POST /admin/users/:id/login-token` → `{url}`; the login
  page exchanges it with `POST /passport/login/token`).
- Invite links: `<app_url>/register?code=<invite code>`. Payment return: gateways go to
  `/api/v1/guest/payment/return/<trade_no>`, which 302s to `/orders/<trade_no>`.
- `/.well-known/change-password` and `/.well-known/passkey-endpoints` point password managers at `/profile?tab=security`.
- Profile links: `GET /user/subscription` lists `profiles[].subscribe_url` (the default profile's link is the plain
  `subscribe_url`, the others add `&profile=<slug>`; `profiles.ts` `profileUrl` rebuilds it when the list is missing).
  Telegram binding opens the backend's `deep_link` (`https://t.me/<bot>?start=<code>`, also shown as a QR code) and
  polls `GET /user/telegram` every 3 s until `bound`.
- Static server (`internal/static`): `<path>/index.html` (prerendered) when present, else SPA fallback to `spa.html` →
  `index.html` (no-cache); precompressed `.br`/`.gz` and `immutable` caching for hashed assets.

## Tests

Vitest 5 + jsdom + Testing Library (`vite.config.ts` `test`: `src/**/*.test.{ts,tsx}` and `lint/*.test.mjs`, setup `src/test/setup.ts` with
`matchMedia` / `IntersectionObserver` / `ResizeObserver` stubs and storage cleanup). Unit tests sit next to the code
(`lib/`, `components/`, `features/**`); `src/test/` holds cross-feature page tests. The i18n test checks that both
locales have the same keys. Query by role + accessible name (several landmarks / labelled elements usually match,
MISTAKES #71); the single-select segmented control is a `radio` group.

## Tooling notes

- `src/routeTree.gen.ts` is generated and git-ignored; `pnpm typecheck|lint|test` regenerate it first
  (`pnpm routes` = resolve the Vite config, which runs the router generator).
- Lint is Oxlint (`.oxlintrc.json`), not ESLint: typescript-eslint needs the compiler API that TypeScript 7 no longer
  ships, and Oxlint's type-aware rules run on `oxlint-tsgolint`, which is built on the same TypeScript 7 compiler as
  `tsc -b`. The config turns on the `correctness`, `suspicious` and `perf` categories, plus the rules the old ESLint
  presets had from other categories (React Compiler rules included). Rules that are off are listed there with the
  reason. Disable a finding with `// oxlint-disable-next-line <rule> -- reason`. The TanStack Query rules still come
  from `@tanstack/eslint-plugin-query`, loaded as an Oxlint JS plugin; JS plugins get no type information, so its
  `no-void-query-fn` rule is not available (see `docs/FRONTEND.md` §1).
- `lint/` holds this project's own rules: mistakes of MISTAKES.md that must not come back. `lint/plugin.mjs` is an Oxlint
  JS plugin (`ggboard/*`, switched on in `.oxlintrc.json`, off for the files a rule sends everybody to); `lint/css.mjs`
  checks the stylesheets with PostCSS (`scripts/lint-css.mjs`, the second half of `pnpm lint`). Every rule has examples
  that must fail and that must pass in `lint/*.test.mjs`. `ggboard/lean-routes` lists the modules a route option may
  import statically, because they stay in the entry of every page. How to add a rule: CONTRIBUTING.md → Project lint
  rules.
- Formatting is oxfmt (`.oxfmtrc.json`, the same options the Prettier config had; migrated with
  `oxfmt --migrate=prettier`). A full check takes about 50 ms against about 3 s for Prettier, so CI runs
  `pnpm format:check` as its own job and an unformatted file fails it. oxfmt is still 0.x: a minor upgrade can move
  output, so upgrade it on its own and commit the reformat with the version bump.
- Design-system rules come from [outtrue](https://github.com/jakubkrehel/outtrue), another Oxlint JS plugin. Its `all`
  config is on (`outtrue/*`) except `no-comments`, which forbids every comment. It is set up for this tree:
  `src/components` is the design-system layer (the primitives), each folder under `src/features` is a surface that may
  not import another (shared code moves to `src/components`, `src/hooks`, `src/lib` or `src/test`), and
  `src/components/INDEX.md` lists every file there. In practice: lengths,
  radii and colours come from theme tokens (`src/styles/theme.css`), never `[12px]` or `#fff`; a component's
  `className` only places it (margin, size, position, flex or grid), and its look comes from a closed `variant` /
  `size` prop or from a wrapper element for inherited text styles; no `!important`; classes are joined with `cx()`,
  not template literals. HeroUI itself is the library under the design system, so its components still take styling
  classes. A live region (`role="status"`, `aria-live`) stays mounted and only its text changes, or screen readers may
  miss it: render it always with `empty:sr-only`, which takes it out of the layout while it has no content, and put the
  condition inside. Sides are logical (`ms-*`, `ps-*`, `start-*`, `rounded-ee-*`), not left and right.
- CI (`.github/workflows/web.yml`) runs lint, typecheck, build and the unit tests as separate jobs at the same time;
  the tests are split into three shards with `vitest --shard`. `testTimeout` is 20 s when `CI` is set (5 s otherwise),
  because hosted runners are slower.
- `pnpm-workspace.yaml` (pnpm ≥ 10 settings; standalone project). New packages younger than pnpm's minimum release age are
  held back. `minimumReleaseAgeExclude` is for an urgent fix only and is removed again afterwards (no entries now).
  Dependabot proposes updates weekly with its own cooldown (`.github/dependabot.yml`, CONTRIBUTING.md → Dependencies).
  Node ≥ 22 (`engines`).
- Three overrides are left in that file, each with its reason next to it: `basic-ftp` 6.2.6 for the proxy agents of
  LHCI and Puppeteer (5.x has open advisories), `minimatch` 11.x (the only patched line) and `cross-spawn` 7.1.2 for
  eslint. LHCI 0.18 made the one for `chrome-launcher` unnecessary. Remove an override when upstream provides a safe version: delete it, run `pnpm install`,
  and validate with `pnpm audit` (including dev dependencies), `pnpm exec lhci healthcheck`, build and Lighthouse.
