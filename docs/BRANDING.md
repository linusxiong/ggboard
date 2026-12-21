# BRANDING.md — site appearance, landing page content and the boot payload

Contract between `internal/settings`, `internal/api/guest`, `internal/static` and `web/`. If the code and this file disagree,
fix the file first. The key table is repeated in `docs/API.md` "Settings keys".

## 1. Settings (group `appearance`, shown after `site`)

`logo` moves from `site` to `appearance`; its key and stored value do not change. An **image value** is `""`, an absolute
http(s) URL, or the path of an uploaded image (`/brand/<hash>.<ext>`, §2).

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
| `footer_links` | json: `[{label, url}]`, ≤ 8 | `[]` | landing footer links; `label` ≤ 40 characters, `url` http(s) or `mailto:` |
| `show_powered_by` | bool | `true` | the "open source under GPL-3.0" line in the landing footer |

## 2. Uploaded images

- `POST /api/v1/admin/site/assets` (admin only, not staff): the raw file as the request body, `Content-Type` = its type. PNG, JPEG, WebP, ICO or
  SVG, at most 512 KiB; the type is decided by the bytes, never by the header alone. Answer `{url: "/brand/<hash>.<ext>", content_type, size, width, height}`
  (`width`/`height` 0 when unknown). Uploading does not change a setting: the admin saves the returned `url` with `PUT /admin/settings`.
- Stored in the database (table `site_assets`), so backups, `ggboard db copy` and multi-container installs need no extra volume. `<hash>` is a content hash:
  the same file twice is one row. Rows no setting refers to are deleted on a later upload once they are older than 24 hours.
- `GET /brand/<hash>.<ext>` (public, outside `/api`): `Cache-Control: public, max-age=31536000, immutable`, `X-Content-Type-Options: nosniff` and a
  `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox` so an SVG opened directly runs nothing. Unknown → 404, never the SPA.
- Saving an image setting with a `/brand/…` path that does not exist is a field error.
- E-mails need an absolute URL: `app_url` + path; without `app_url` the mail header falls back to the site name.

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
`cta_body` 300, `q` 120, `a` 1000; at most 6 `features` and 12 `faq`. `icon` is one of `shield` `route` `devices` `bolt` `globe` `lock` `sparkles`
`gauge` `server` `support` `wallet` `play`. Unknown locales, fields and icons are field errors (`landing_content.zh-CN.features.0.icon`).

## 4. `GET /guest/config` additions

```json
{
  "logo": "", "logo_dark": "", "logo_display": "icon_text", "favicon": "", "accent": "blue",
  "landing": { "hero_effect": "network", "sections": ["features", "…"], "content": { "zh-CN": {}, "en": {} } },
  "footer": { "text": "", "links": [{ "label": "", "url": "" }], "powered_by": true }
}
```

## 5. Served HTML (`internal/static`)

The landing page used to show plans only after HTML → CSS → first paint → entry JS → `/guest/plans` → a lazy chunk. The server now puts what the page needs into
the HTML:

- `<script type="application/json" id="gg-data">{"config": <GET /guest/config data>, "plans": <GET /guest/plans data>}</script>` right before `</body>`
  of **every** HTML document; `plans` only in the landing page (`index.html`). JSON with `<`, `>`, `&`, U+2028 and U+2029 escaped (what `encoding/json`
  does). It is a data block, which the CSP (`script-src 'self'`) does not block. If plans cannot be read, the key is absent and the page fetches them.
- `<html … data-accent="purple" data-hero-effect="aurora">`: `data-accent` is left out for `blue`; `data-hero-effect` always present.
- `<meta name="gg-logo">` as before, plus `gg-logo-dark` and `gg-logo-display` when set, and the logo `<img>` swapped into prerendered pages.
- `<link rel="icon">`, `apple-touch-icon` and the manifest icons follow `favicon`.
- **Text slots.** An element of a prerendered page whose text an admin can replace has `data-slot="<name>"` as its **last** attribute and contains only text.
  The server replaces that text with the escaped `zh-CN` content (snapshots are Chinese). Names: `hero.eyebrow`, `hero.title`, `hero.highlight`,
  `hero.subtitle`, `hero.cta_primary`, `hero.cta_secondary`. Everything below the hero is outside the first viewport and is left to the app.
- The documents are rebuilt only when their inputs change (settings version, plan snapshot, file), kept with their gzip encoding, and carry a matching `ETag`.

Without the block (`vite` dev server, an old binary) the frontend falls back to the two requests.

## 6. Plan snapshot

`GET /guest/plans` and the boot payload share one in-memory snapshot of the public plan list: replaced at once when an admin writes a plan, and refreshed
in the background at most every 15 s (seats and reservations change without a plan write; checkout checks capacity itself). Concurrent misses run one query.
