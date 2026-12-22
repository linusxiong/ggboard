# BRANDING.md — site appearance, landing page content and the boot payload

Contract between `internal/settings`, `internal/api/guest`, `internal/static` and `web/`. If the code and this file disagree,
fix the file first. The key table is repeated in `docs/API.md` "Settings keys".

## 1. Settings (group `appearance`, shown after `site`)

`logo` moves from `site` to `appearance`; its key and stored value do not change. An **image value** is `""`, an absolute
http(s) URL, or the path of an uploaded image (`/brand/<hash>.<ext>`, §2). Without a `logo`, `logo_dark` and `logo_display` have no effect: the config and
the served HTML then report `""` and `icon_text`, whatever is stored. A stored value this version does not accept counts as the default.

| key | type | default | meaning |
| --- | --- | --- | --- |
| `logo` | image | `""` | replaces the built-in mark: header, sidebar, sign-in pages, e-mails |
| `logo_dark` | image | `""` | used instead of `logo` in dark appearance; `""` = `logo` |
| `logo_display` | `icon_text` \| `image` | `icon_text` | `icon_text`: 28 px square next to the site name. `image`: the image alone (a word mark), 28 px high, at most 160 px wide; the site name stays as the accessible name |
| `favicon` | image | `""` | browser-tab, home-screen and manifest icon; `""` = `logo` when set, else the built-in one |
| `brand_accent` | `blue` `indigo` `purple` `pink` `red` `orange` `green` `teal` `graphite` | `blue` | accent of buttons, links, focus rings, selection. Presets, not a free colour: each has light and dark values that keep text at 4.5:1 |
| `landing_hero_effect` | `network` `particles` `aurora` `none` | `network` | background of the landing hero |
| `landing_sections` | strings, each one of `features` `routing` `plans` `steps` `clients` `faq` `cta` | all, in this order | sections shown under the hero, in display order; duplicates are dropped; `[]` = hero and footer only |
| `landing_content` | json (§3) | `{}` | texts per locale |
| `footer_text` | string, ≤ 300 characters, one line | `""` | plain text in the landing footer (company, ICP number) |
| `footer_links` | json: `[{label, url}]`, ≤ 8 | `[]` | landing footer links; `label` ≤ 40 characters, `url` http(s) or `mailto:`; both are required, a row with neither is dropped |
| `show_powered_by` | bool | `true` | the "open source under GPL-3.0" line in the landing footer |

## 2. Uploaded images

- `POST /api/v1/admin/site/assets` (admin only, not staff): the raw file as the request body, `Content-Type` = its type. PNG, JPEG, WebP, ICO or
  SVG, at most 512 KiB; PNG, JPEG and WebP at most 4096 px a side; the type is decided by the bytes, never by the header alone. Answer `{url: "/brand/<hash>.<ext>", content_type, size, width, height}`
  (`width`/`height` 0 when unknown). Uploading does not change a setting: the admin saves the returned `url` with `PUT /admin/settings`.
- An SVG is accepted when it is well-formed XML with an SVG root and has no DOCTYPE or entities, no `script`, `foreignObject` or HTML elements, no `on…`
  attributes (nor an animation that sets one), and no reference to another file: `href` and `url()` may point to `#ids` or `data:` raster images only.
- A refused file is a 400 with the reason on the field `file`; more than 512 KiB is 413, a form or JSON body 415.
- Stored in the database (table `site_assets`), so backups and `ggboard db copy` include them and containers need no extra volume. `<hash>` is a content hash:
  the same file twice is one row. Rows no setting refers to are deleted on a later upload once their last upload or use is more than 24 hours ago.
- `GET /brand/<hash>.<ext>` (public, outside `/api`): `Cache-Control: public, max-age=31536000, immutable`, `X-Content-Type-Options: nosniff` and a
  `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox` so an SVG opened directly runs nothing; `ETag`, `HEAD`, ranges, gzip for SVG. Unknown → 404, never the SPA.
- Saving an image setting with a `/brand/…` path that does not exist is a field error.
- E-mails need an absolute URL: `app_url` + path. Without `app_url`, and for an uploaded SVG (Gmail and Outlook do not show SVG), the mail header is the
  site name.

## 3. `landing_content`

```json
{
  "zh-CN": {
    "eyebrow": "", "title": "", "highlight": "", "subtitle": "", "cta_primary": "", "cta_secondary": "",
    "features_title": "", "features": [{ "icon": "shield", "title": "", "body": "" }],
    "plans_title": "", "plans_subtitle": "",
    "faq": [{ "q": "", "a": "" }],
    "cta_title": "", "cta_body": ""
  },
  "en": {}
}
```

Every field is optional. Missing or `""` = the built-in text of that locale; a missing or empty `features` / `faq` = the built-in list. Values are plain
text (rendered as text, never as HTML or Markdown), trimmed. Limits: titles and buttons 80 characters, `eyebrow` 60, `subtitle`, `body`, `plans_subtitle`,
`cta_body` 300, `q` 120, `a` 1000; at most 6 `features` and 12 `faq`; all texts together at most 60 KiB as stored (a `TEXT` column holds 64 KiB on MySQL). `icon` is one of `shield` `route` `devices` `bolt` `globe` `lock` `sparkles`
`gauge` `server` `support` `wallet` `play`; an empty one is saved as `sparkles`. Only `subtitle`, `plans_subtitle`, `cta_body`, `body` and `a` may have
line breaks. A feature needs a `title`, a question an answer and the other way round; rows without any text are dropped. Unknown locales, fields and icons are
field errors (`landing_content.zh-CN.features.0.icon`). A save replaces the whole value; empty texts are not stored, so `GET` returns only what is set.

Two admin pages edit parts of this value, so each builds what it sends from the settings on the server at that moment and changes only its own part:

- `/admin/faq` (administrators, not staff) edits `faq` of both locales and whether `landing_sections` contains `faq`. It shows the built-in questions as
  ordinary rows. A list that equals the built-in one is not stored (`faq` is left out), so later versions can still improve the built-in texts. Switched
  on again, the section goes after everything it follows in the default order.
- Settings → Appearance edits every other text and keeps the stored `faq` as it is.

## 4. `GET /guest/config` additions

```json
{
  "logo": "", "logo_dark": "", "logo_display": "icon_text", "favicon": "", "accent": "blue",
  "landing": { "hero_effect": "network", "sections": ["features", "…"], "content": { "zh-CN": {}, "en": {} } },
  "footer": { "text": "", "links": [{ "label": "", "url": "" }], "powered_by": true }
}
```

`content` always has both locales; the fields inside are present only when an administrator set them.

## 5. Served HTML (`internal/static`)

The landing page used to show plans only after HTML → CSS → first paint → entry JS → `/guest/plans` → a lazy chunk. The server now puts what the page needs into
the HTML:

- `<script type="application/json" id="gg-data">{"config": <GET /guest/config data>, "plans": <GET /guest/plans data>}</script>` right before `</body>`
  of **every** HTML document; `plans` only in the landing page (`index.html`). JSON with `<`, `>`, `&`, U+2028 and U+2029 escaped (what `encoding/json`
  does). It is a data block, which the CSP (`script-src 'self'`) does not block. If plans cannot be read within 500 ms, the key is absent and the page
  fetches them.
- `<html … data-accent="purple" data-hero-effect="aurora">`: `data-accent` is left out for `blue`; `data-hero-effect` always present.
- `<meta name="gg-logo">` as before, plus `gg-logo-dark` when set and `gg-logo-display` when it is `image`; none of them without a `logo`.
- **Logo in prerendered pages.** Each `<svg data-brand-mark>` becomes the markup `web/src/components/Logo.tsx` renders, `logoTags` in `internal/static/html.go`:
  - `icon_text`: `<img src="URL" width="28" height="28" alt="" decoding="async" class="size-7 shrink-0 object-contain">`
  - `image`: no `width`, class `h-7 w-auto max-w-40 shrink-0 object-contain`, and the `<span>` **right after** the mark (the site name) gets
    `class="sr-only"` in place of its classes. A page that puts anything between the mark and the name keeps the name visible.
  - with `logo_dark`: the first image has the extra class `brand-logo-light`, and a second one follows with the dark URL, `loading="lazy"` after
    `decoding="async"` and the extra class `brand-logo-dark`; CSS hides one of them.
- `<link rel="icon">`, `apple-touch-icon` and the manifest icons follow `favicon`, else `logo`, else stay as built. `type` and the manifest's `sizes` come from
  the uploaded image, or from the file extension of an external one (unknown: no `type`, `sizes: "any"`).
- **Text slots.** An element of a prerendered page whose text an admin can replace has `data-slot="<name>"` and contains only text
  (an element with child elements is left alone). The server replaces that text with the escaped `zh-CN` content (snapshots are Chinese). Names: `hero.eyebrow`, `hero.title`, `hero.highlight`,
  `hero.subtitle`, `hero.cta_primary`, `hero.cta_secondary`. Everything below the hero is outside the first viewport and is left to the app.
- The documents are rebuilt only when their inputs change (settings version, plan snapshot, file), kept with their gzip encoding, and carry a matching `ETag`. Text from the settings is escaped and never searched
  for slots or the built-in name.

Without the block (`vite` dev server, an old binary) the frontend falls back to the two requests. It uses the block for the first page load only and then
removes it (`web/src/router.tsx`): a tab that stays open asks again, and an answer to `/guest/config` always replaces older data.

## 6. Plan snapshot (`plansvc.GuestCache`)

`GET /guest/plans` and the boot payload share one in-memory snapshot of the public plan list: replaced at once when an admin writes a plan, and refreshed
in the background at most every 15 s (seats and reservations change without a plan write; checkout checks capacity itself). Concurrent misses run one query.

- The refresh is started by a request: an idle panel runs no query. A snapshot older than 5 minutes is not served; the request waits for the new one.
- A query that started before a write never replaces the state after it (generation counter, MISTAKES #242).
- When the query fails, an old snapshot is served on, unless a plan was written since; then the API answers 500 and the page comes without `plans`. The next
  query runs after 1 s at the earliest.
- `ggboard import xboard` and `ggboard db copy` are separate processes; a running server sees their plans with the next refresh.
