# Plan: Lead Forms

Status: proposed, waiting for approval · Branch: `lead-forms` · Written 2026-12-23

## 1. Goal

Let staff create as many lead-capture forms as they need, without a developer, and see where every lead came from.

- **Form builder:** pick the fields, mark them required or optional, set the title, intro and thank-you text.
- **Ways to share each form:** a public link (`kansas.edu.np/f/<slug>`), a QR code to download, and embed code for other websites.
- **Source tracking:** the link, QR code or campaign each lead came from (Facebook, TikTok, a seminar, a brochure, a partner site), plus UTM tags and the referring site.
- **One inbox:** form submissions go into the existing **Enquiries** list, so the status, notes, export and notification workflow stays the same.

## 2. What exists today (and what we reuse)

| Piece | Today | Plan |
|---|---|---|
| `enquiries` table | name, email, phone, message, course, country, visa_type, `source` (`contact`/`visa`/`visa-check`/`popup`), status, notes, `details` JSONB (`[{label, value}]`) | Reuse. Add `form_id` and tracking columns |
| `POST /api/enquiries` | 3 fixed forms, honeypot, `formLimiter` rate limit, `notifyEnquiry` (email/push) | Reuse the limiter, honeypot and notifications for the new submit endpoint |
| Admin → Enquiries | list, filters, detail page, CSV export, dashboard `bySource` chart | Add Form and Campaign filters and columns, show answers and source on the detail page |
| Visitor analytics | stores the referrer for each visit, but it isn't linked to leads | Capture the first-visit source in the browser and send it with each lead |
| RBAC | `enquiries.manage` | Forms are managed under `enquiries.manage` (no new permission in v1) |
| Framing | **No `X-Frame-Options` / `frame-ancestors` anywhere**: any site can frame any page, admin included | Fix as part of this work: deny framing site-wide and allow it only on `/embed/*` |

## 3. Data model: migration `021_lead_forms.sql`

```sql
CREATE TABLE lead_forms (
  id              BIGSERIAL PRIMARY KEY,
  slug            TEXT NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,60}$'),
  name            TEXT NOT NULL,                 -- internal name, e.g. "Seminar – Dec 2026"
  title           TEXT NOT NULL,                 -- shown to the visitor
  intro           TEXT NOT NULL DEFAULT '',
  fields          JSONB NOT NULL,                -- ordered field definitions (below)
  submit_label    TEXT NOT NULL DEFAULT 'Submit',
  success_message TEXT NOT NULL DEFAULT 'Thank you! A counsellor will contact you soon.',
  default_source  TEXT NOT NULL DEFAULT '',      -- used when the link has no ?src=
  active          BOOLEAN NOT NULL DEFAULT true,
  created_by      BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE enquiries DROP CONSTRAINT enquiries_source_check;
ALTER TABLE enquiries ADD CONSTRAINT enquiries_source_check
  CHECK (source IN ('contact', 'visa', 'visa-check', 'popup', 'form'));
ALTER TABLE enquiries
  ADD COLUMN form_id       BIGINT REFERENCES lead_forms(id) ON DELETE SET NULL,
  ADD COLUMN campaign      TEXT NOT NULL DEFAULT '',   -- ?src= value, e.g. "facebook", "seminar-bhaktapur"
  ADD COLUMN utm_source    TEXT NOT NULL DEFAULT '',
  ADD COLUMN utm_medium    TEXT NOT NULL DEFAULT '',
  ADD COLUMN utm_campaign  TEXT NOT NULL DEFAULT '',
  ADD COLUMN referrer_host TEXT NOT NULL DEFAULT '',
  ADD COLUMN landing_path  TEXT NOT NULL DEFAULT '',
  ADD COLUMN channel       TEXT NOT NULL DEFAULT '';  -- link | qr | embed | website
CREATE INDEX enquiries_form_id_idx  ON enquiries (form_id);
CREATE INDEX enquiries_campaign_idx ON enquiries (campaign) WHERE campaign <> '';
```

- Deleting a form is allowed only when it has no leads; otherwise it is **archived** (`active = false`). Leads keep their answers either way, because the answers are copied into `details`.
- The migration seeds three **inactive** starter forms that staff can copy: *Seminar sign-up*, *Social media campaign* and *Walk-in / office visit*.

### Field definition (one entry in `fields`)

```json
{ "key": "ielts_score", "type": "select", "label": "IELTS score", "required": false,
  "options": ["Not taken yet", "5.5", "6.0", "6.5", "7.0+"], "placeholder": "", "help": "" }
```

**Field types:** `text`, `textarea`, `email`, `phone`, `number`, `date`, `select`, `radio`, `checkboxes`, `consent`, plus ready-made presets:

| Preset | Type |
|---|---|
| Country of interest | select from the site's country list, mapped to `enquiries.country` |
| Course or subject | text, mapped to `enquiries.course` |
| Study level | select: Bachelor's, Master's, Diploma, PhD |
| Intake | select: next 4 intakes, computed |
| IELTS / PTE score | select |
| Highest qualification | select, with a GPA or percentage box |

**Rules:**
- **Name** and **Phone** are always present and required, because most leads in Nepal are followed up by phone. **Email** is present by default but can be optional (useful at seminars).
- Fields mapped to columns (name, email, phone, message, country, course) fill those columns. Every other answer is stored in `details` as `{label, value}`, so the current Enquiries detail page and CSV export show it with no extra work.
- Limits: 30 fields per form, 50 options per field, 120-character labels, 2,000-character answers.

## 4. Backend (Go)

**Store** (`internal/store/forms.go`)
- `ListForms` (with lead counts: total and last 30 days), `GetForm`, `GetFormBySlug`, `SaveForm`, `ArchiveForm`, `DeleteForm` (`ErrConflict` when it has leads).
- `CreateEnquiry` writes the new columns.
- `EnquiryFilter` gains `FormID` and `Campaign`.
- Stats gain `ByCampaign` and `ByForm`.

**Admin API** (all behind `s.need("enquiries.manage", …)`)

| Route | Purpose |
|---|---|
| `GET /api/admin/forms` | list with counts |
| `POST /api/admin/forms` | create; the slug is generated from the name and can be edited |
| `GET /api/admin/forms/{id}` | read one form |
| `PUT /api/admin/forms/{id}` | update. Changing fields doesn't affect existing leads |
| `POST /api/admin/forms/{id}/duplicate` | copy as a draft |
| `DELETE /api/admin/forms/{id}` | delete, or 409 → suggest archiving |

**Public API**

| Route | Purpose |
|---|---|
| `GET /api/forms/{slug}` | active forms only; returns title, intro, fields and labels (no internal name, no counts). 404 when inactive |
| `POST /api/forms/{slug}/submit` | `s.rateLimited(s.formLimiter, …)`, honeypot `website` field |

On submit:
- Answers are checked **on the server against the stored field definitions**: required fields, type, allowed options, lengths. Unknown keys are dropped.
- The tracking values (`src`, `utm_*`, referrer host, landing path, channel) are trimmed, lower-cased and limited to 80 characters each. The referrer is stored as a hostname only.
- The enquiry is created with `source = 'form'` and `form_id`, then `notifyEnquiry` runs, so email and push say *"New lead from Seminar – Dec 2026 (src: seminar-bhaktapur)"*.

**Existing forms:** contact, visa check and the pop-up also send the stored first-visit tracking, so *every* lead has a source, not only lead-form leads.

## 5. Source tracking: how it works

1. **When someone first arrives** on any page, a small script saves to `sessionStorage`:
   - `?src=`, `utm_source`, `utm_medium` and `utm_campaign`;
   - the referrer hostname;
   - the landing path.

   This is *first touch*: a visitor who arrives from Facebook and fills in a form three pages later is still counted as Facebook.
2. **Explicit values win:** a `?src=` on the form link itself overrides the stored value.
3. **Channel:**
   - `qr` when the link was generated as a QR code (the QR link carries `&ch=qr`);
   - `embed` when submitted from the embed page;
   - `link` for direct form links;
   - `website` for the built-in forms.
4. **No cookies and no third-party calls.** It fits the existing cookie-consent model: sessionStorage for the tab only, sent only with a form the visitor submits.

**Link builder in the admin:** pick a form and type or choose a source (Facebook, TikTok, Instagram, WhatsApp, Seminar, Brochure, Partner, Custom…). You get:
`https://kansas.edu.np/f/seminar-dec-2026?src=seminar-bhaktapur`

## 6. Frontend

### Public pages
- **`/f/[slug]`:**
  - a form page inside the normal site layout (header, footer, mobile bar);
  - title, intro and fields rendered from the definition;
  - client-side validation that matches the server;
  - the success message after submitting;
  - `noindex` by default, because campaign pages shouldn't compete with the main pages in Google.
- **`/embed/f/[slug]`:**
  - the same form with no header or footer, a transparent background and compact spacing;
  - it reports its height to the parent page through `postMessage`, so the iframe fits its content with no inner scrollbar.
- **Embed snippet** shown in the admin:
  ```html
  <iframe src="https://kansas.edu.np/embed/f/seminar-dec-2026?src=partner-xyz"
          style="width:100%;border:0;min-height:520px" title="Kansas enquiry form" loading="lazy"></iframe>
  <script src="https://kansas.edu.np/embed.js" async></script>
  ```
  `embed.js` (under 1 KB) only listens for the height message and resizes the iframe. The form still works without it.
- **Headers:**
  - `Content-Security-Policy: frame-ancestors 'self'` and `X-Frame-Options: SAMEORIGIN` on every route;
  - `frame-ancestors *` only on `/embed/*`.

  This also closes the existing clickjacking gap on the admin pages. The `/embed/*` pages also need to bypass the Cloudflare page-cache rule, or get their own short `s-maxage`.

### Admin pages
- **Admin → Lead Forms** (`/admin/lead-forms`), in the Enquiries nav group:
  - a list with the name, public link, active toggle, total leads, leads in the last 30 days and last lead date;
  - actions: Edit, Share, Duplicate, View leads (opens Enquiries filtered to the form), Archive or Delete.
- **Form editor:**
  - left side: settings (name, slug, title, intro, button text, thank-you text, default source);
  - field list: add a field from a menu of types and presets; reorder with up/down buttons (keyboard-accessible, no drag library); edit the label, help text, placeholder, required flag and options;
  - right side: a live preview using the same component as the public page.
- **Share panel:**
  - link builder with a source picker and a copy button;
  - QR code preview with **PNG (1024 px)** and **SVG** downloads, named `kansas-<slug>-<src>.png`;
  - the embed code with a copy button.
- **QR library:** the `qrcode` npm package (MIT, no dependencies). It is loaded only in the admin, so public pages don't get bigger. The QR code always encodes the full link with `src` and `ch=qr`.
- **Enquiries:**
  - list: new **Form** and **Source** filters and columns;
  - detail page: a "Where this lead came from" box (form, campaign, UTM, referrer, landing page, channel);
  - CSV export: the new columns.
- **Dashboard:** new **Leads by source** and **Leads by form** charts next to the current `bySource`, using the existing chart setup.

## 7. Security and privacy
- **Spam:** the same rate limiter and honeypot as the current forms. The public form endpoint never reveals internal names, counts or inactive forms.
- **Validation:** all on the server against the stored definition, never trusting the client's list of fields. There's a maximum request size and no HTML is rendered from answers (shown as text).
- **Consent:** an optional `consent` field type ("I agree to be contacted by Kansas…"). The agreement text and time are saved in `details`.
- **File uploads:** none in v1, which keeps the attack surface and storage small.
- **Access:** only staff with `enquiries.manage` can create or see forms and their leads (Admin, Manager, Counsellor and Receptionist roles).

## 8. Testing
- **Go store tests** (against `kansas_test`): form create/update/archive/delete, the delete-conflict check, lead counts, filters by form and campaign, stats.
- **Go API tests:**
  - field checks for each type: required, options, lengths, unknown keys dropped;
  - an inactive form returns 404;
  - honeypot;
  - rate limit;
  - tracking fields are cleaned and stored;
  - RBAC: a Teacher or Editor gets 403;
  - existing contact, visa and popup forms still work.
- **Playwright** on the e2e stack (127.0.0.1:3100 / :8090), never on production:
  1. Create a form.
  2. Open `/f/<slug>?src=seminar` and submit.
  3. Check the lead appears in Enquiries with the form and campaign.
  4. Download the QR PNG and decode it (`jsqr` in the test only) to check it holds the right link.
  5. Embed the form in a test HTML page served on another port, submit, and check `channel = embed` and that the iframe resizes.
  6. Check `/admin` can't be framed but `/embed/*` can.
- **Screenshots** on desktop and mobile before asking for go-live.

## 9. Delivery phases

| # | Phase | Contents | Estimate |
|---|---|---|---|
| 1 | Data and API | migration 021, store, admin and public API, tests | 0.5 day |
| 2 | Tracking | first-touch capture, sent by all forms (including the existing 3) | 0.15 day |
| 3 | Public form | `/f/[slug]`, shared form renderer, success state | 0.25 day |
| 4 | Admin builder | list, editor with live preview, archive/duplicate | 0.4 day |
| 5 | Sharing | link builder, QR (PNG/SVG), `/embed/f/[slug]`, `embed.js`, framing headers | 0.3 day |
| 6 | Reporting | Enquiries filters, columns, detail box, CSV, dashboard charts | 0.25 day |
| 7 | Checks and release | Playwright run, screenshots, your review, merge, deploy | 0.15 day |

**Total: about 2 working days.**

All phases go on `lead-forms` and are tested on the e2e stack. The live site changes **only after your go-ahead**. The migration only adds a table and columns, so current data is untouched. I take a fresh database backup just before the deploy.

## 10. Not in v1 (possible later)
- Show/hide fields based on earlier answers (conditional logic), and multi-step forms.
- File uploads (passport, transcripts).
- An automatic reply email to the student, which needs SMTP to be set up first.
- Facebook / TikTok Lead Ads integration (pulling leads directly from ad forms).
- An offline seminar mode on a tablet that syncs when back online.
- Assigning a counsellor per form or per round-robin.
- A/B testing of forms.

## 11. Decisions needed from you
1. **Email:** required on every form, or optional per form? (Plan: optional per form; name and phone always required.)
2. **Who manages forms:** everyone with Enquiries access, or Admin and Manager only through a new `forms.manage` permission? (Plan: everyone with Enquiries access.)
3. **Link address:** `/f/<slug>` or a longer `/apply/<slug>`?
4. **Starter forms:** do the three suggested ones (Seminar, Social media, Walk-in) fit, or do you want others?
