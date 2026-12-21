# Shared components

Every file under `src/components`, one line each. Oxlint's `design-system/index-in-sync` rule (outtrue) fails when a
file is missing here or a line names a file that is gone. Features import these; they never import each other
(`design-system/no-cross-surface-imports`).

## Root

- AccessLogList: subscription access log rows, user card and admin drawer. `@/components/AccessLogList.tsx`
- AriaProviders: React Aria locale and router context for HeroUI. `@/components/AriaProviders.tsx`
- Captcha: Turnstile / reCAPTCHA / hCaptcha widget. `@/components/Captcha.tsx`
- ComingSoon: placeholder body for a route with no page yet. `@/components/ComingSoon.tsx`
- CopyButton: copies a value and confirms it. `@/components/CopyButton.tsx`
- EmptyState: empty or unavailable content, `size` `md` or `sm`. `@/components/EmptyState.tsx`
- ErrorBoundary: catches a render error and shows a fallback. `@/components/ErrorBoundary.tsx`
- FirstCommit: hands the prerendered snapshot over to React. `@/components/FirstCommit.tsx`
- FormError: form-level error, announced. `@/components/FormError.tsx`
- Formatters: `Money`, `Traffic` and `DateTime` in the current locale. `@/components/Formatters.tsx`
- HelpTip: the ⓘ popover for second-level explanations, and `TitleWithHelp`. `@/components/HelpTip.tsx`
- LazyCaptcha: `Captcha` loaded on demand. `@/components/LazyCaptcha.tsx`
- LoadingPage: full-area loading state and the `Spinner`. `@/components/LoadingPage.tsx`
- LocaleToggle: icon button that switches the UI language. `@/components/LocaleToggle.tsx`
- Logo: the brand mark with an optional word mark. `@/components/Logo.tsx`
- Markdown: sanitised Markdown, `size` and `variant` for the look. `@/components/Markdown.tsx`
- NotFound: lazy wrapper for the not-found page. `@/components/NotFound.tsx`
- NotFoundPage: the 404 page body. `@/components/NotFoundPage.tsx`
- PageShell: page title, subtitle, help and actions. `@/components/PageShell.tsx`
- QRCode: QR code as inline SVG, loaded on demand. `@/components/QRCode.tsx`
- QueryStatus: renders a query's data, its placeholder or its error. `@/components/QueryStatus.tsx`
- RouteError: lazy wrapper for the route error page. `@/components/RouteError.tsx`
- RouteErrorPage: route error message with retry. `@/components/RouteErrorPage.tsx`
- Section: titled card section with help. `@/components/Section.tsx`
- SegmentedControl: segmented control and `SegmentedTabs`. `@/components/SegmentedControl.tsx`
- SiteMoney: `Money` in the site currency. `@/components/SiteMoney.tsx`
- StatCard: a labelled number tile. `@/components/StatCard.tsx`
- ThemeToggle: switches to the other scheme, or back to following the system. `@/components/ThemeToggle.tsx`
- TrafficBar: traffic used as a bar. `@/components/TrafficBar.tsx`
- TrafficRing: traffic used as an activity ring. `@/components/TrafficRing.tsx`

## auth

- EmailCodeButton: sends an email code, with a cooldown. `@/components/auth/EmailCodeButton.tsx`

## charts

- BarChart: SVG column chart. `@/components/charts/BarChart.tsx`
- LineChart: SVG line and area chart. `@/components/charts/LineChart.tsx`
- Sparkline: tiny trend line for stat tiles. `@/components/charts/Sparkline.tsx`
- chart-utils: chart types and hooks. `@/components/charts/chart-utils.ts`
- parts: legend, tooltip and the hidden data table. `@/components/charts/parts.tsx`
- scale: scale and path helpers. `@/components/charts/scale.ts`

## data-table

- DataTable: TanStack Table rendered with the HeroUI table. `@/components/data-table/DataTable.tsx`
- DragHandle: grip button for reordering a row. `@/components/data-table/DragHandle.tsx`
- features: extra column options for `DataTable`. `@/components/data-table/features.ts`
- reorder: helpers for drag-to-reorder. `@/components/data-table/reorder.ts`
- sort: API `sort` parameter to table sorting state. `@/components/data-table/sort.ts`
- useRowReorder: drag-to-reorder rows with React Aria. `@/components/data-table/useRowReorder.tsx`

## editor

- MarkdownEditor: Markdown textarea with a toolbar and preview. `@/components/editor/MarkdownEditor.tsx`
- markdownEdit: text edits behind the toolbar. `@/components/editor/markdownEdit.ts`

## effects

- CountUp: counts a number up once visible. `@/components/effects/CountUp.tsx`
- RollingNumber: a formatted amount whose digits roll to a new value; decorative, put the amount itself next to it. `@/components/effects/RollingNumber.tsx`
- enhance: `useEnhance(ref, load)`, loads an effect and mounts it on an element that is complete without it, once idle and near the viewport. `@/components/effects/enhance.ts`
- flow: `mountFlow`, lights that travel along the wires of the routing diagram. `@/components/effects/flow.ts`
- globe: `mountGlobe`, the dotted globe with arcs between places (hero `network`). `@/components/effects/globe.ts`
- lattice: `mountLattice`, a field of dots that scatter from the pointer and spring back (hero `particles`, closing panel). `@/components/effects/lattice.ts`
- pause: `usePaused()`, `setPaused()`, the visitor's switch for motion that runs by itself. `@/components/effects/pause.ts`
- pointer: `mountTilt`, `mountDock`, `mountMagnet`, pieces that answer a mouse. `@/components/effects/pointer.ts`
- reveal: `mountReveal`, entrance on scroll for `[data-reveal]`. `@/components/effects/reveal.ts`
- spring: `spring()` and `step()`, a damped spring for the effects. `@/components/effects/spring.ts`
- stage: `createStage()`, a canvas loop that stops when nobody can see it. `@/components/effects/stage.ts`
- useInView: true once an element has scrolled into view. `@/components/effects/useInView.ts`

## feedback

- ConfirmDialog: confirmation dialog. `@/components/feedback/ConfirmDialog.tsx`
- ConfirmHost: renders pending `confirm()` requests. `@/components/feedback/ConfirmHost.tsx`
- DrawerClose: drawer close button with a localized label. `@/components/feedback/DrawerClose.tsx`
- ModalClose: modal close button with a localized label. `@/components/feedback/ModalClose.tsx`
- OverlayPresence: keeps a dialog or drawer mounted while it closes, so its exit plays. `@/components/feedback/OverlayPresence.tsx`
- overlayOpen: `useOverlayOpen()`, the open state an `OverlayPresence` passes to the overlay inside it. `@/components/feedback/overlayOpen.ts`
- ToastHost: renders toasts. `@/components/feedback/ToastHost.tsx`
- ToastMount: mounts the toast host and the live region. `@/components/feedback/ToastMount.tsx`
- confirm: imperative `confirm()`. `@/components/feedback/confirm.ts`

## form

- ChipSelect: multi-select as toggle chips. `@/components/form/ChipSelect.tsx`
- SaveBar: unsaved-changes bar with save and reset. `@/components/form/SaveBar.tsx`
- TagInput: token field for string lists. `@/components/form/TagInput.tsx`
- context: TanStack Form contexts. `@/components/form/context.ts`
- controls: controlled selects, toggles and chips outside a form. `@/components/form/controls.tsx`
- fieldError: form errors to messages. `@/components/form/fieldError.ts`
- fields: HeroUI fields bound to TanStack Form. `@/components/form/fields.tsx`
- focus: focuses the first invalid field. `@/components/form/focus.ts`
- parts: field label, hint and error pieces. `@/components/form/parts.tsx`
- submitError: puts submit errors on fields or the form. `@/components/form/submitError.ts`
- tags: splits pasted text into tags. `@/components/form/tags.ts`
- unit: field label with a spoken unit. `@/components/form/unit.tsx`

## icons

- inline: inline icons for the public pages. `@/components/icons/inline.tsx`
- PaymentIcon: any payment icon value at a fixed size. `@/components/icons/payments/PaymentIcon.tsx`
- glyphs: built-in payment method marks. `@/components/icons/payments/glyphs.tsx`
- presets: preset payment icons and the icon value format. `@/components/icons/payments/presets.ts`

## layout

- AppShell: signed-in shell with sidebar and tab bar. `@/components/layout/AppShell.tsx`
- AuthLayout: layout of the sign-in pages. `@/components/layout/AuthLayout.tsx`
- nav: navigation entries for both shells. `@/components/layout/nav.ts`

## native

- NativeButton: native button with HeroUI's button CSS. `@/components/native/NativeButton.tsx`
- NativeField: native input with HeroUI's text field CSS, `variant` `text`, `code` or `otp`. `@/components/native/NativeField.tsx`
