# Plan: Quotations

Status: proposed, waiting for approval · Branch: `quotations` · Written 2026-12-25
Related: [Lead Forms](lead-forms.md) and [Interested Services](interested-services.md), both live since 2026-12-25. A quotation hangs off an **interest**: it is how a counsellor answers "how much will this cost me?" for what the lead wants.

## 1. Goal

Give each lead a clear, honest **estimate of the total cost**: Kansas's own service fees plus the money they will pay to universities, embassies and others. Make it quick to put together, easy to share on WhatsApp, and easy to compare when there is more than one option.

An example quotation:

> **Option A: Master's in IT, University of X, UK, Sep 2027**
> Kansas fees: Student Visa service NPR 50,000 · SOP & documentation NPR 15,000
> Paid to others (estimates): Tuition, first year £16,500 · Visa application fee £… · Immigration health surcharge £… · Living costs to show £…
> **Total about NPR 38.4 lakh** (rates as of 25 Dec 2026) · ✓ within the NPR 40 lakh budget · valid until 24 Jan 2027

- **Templates:** a counsellor picks "UK Master's package", sets the university and the tuition fee, and sends it in about a minute.
- **Within budget:** each option shows whether it fits the budget recorded on the interest, so counsellors can suggest options the lead can afford.
- **Several options:** send Option A (UK), Option B (Australia) and Option C (a cheaper UK university). The lead sees them side by side.
- **Share:** a private link that opens on a phone, a WhatsApp button, and a page that prints cleanly or saves as PDF. Email comes later, once SMTP is set up.
- **Response:** the lead can tap "I'd like to go with this option" or "I have questions". The counsellor is told and the interest moves forward.

## 2. What exists today

| Piece | Today | Gap |
|---|---|---|
| `services` (migration 022) | Name, category, public or hidden | No price |
| `lead_interests` | Status includes **quoted**; has `budget_npr`, country, level, intake, university | Nothing produces a quote; "quoted" is set by hand |
| `university_requirements` (UK only) | `fee_ug_min/max`, `fee_pg_min/max`, `deposit_gbp`; all **unverified** | Can pre-fill a tuition line, clearly labelled as an estimate to check |
| Funding calculator (`/tools/funding-calculator`) | Public tool for UK show-money | Same idea for one country; not linked to a lead |
| Email | No SMTP yet | Share by link and WhatsApp in v1 |
| PDF | No PDF library, and server memory is tight | Use a print stylesheet: the browser's "Save as PDF" gives a clean PDF at no server cost |

## 3. Key design decisions

1. **One quotation is one option.** "Several options" means several quotations for the same person. The shared page shows the one you sent, plus the person's other open options side by side. There is no separate "bundle" object.
2. **Two kinds of line, kept visibly apart:**
   - **Kansas fees**: what we charge. These are firm prices.
   - **Paid to others**: tuition, visa fee, health surcharge, insurance, flights, living costs to show. These are always shown as **estimates**, with who they are paid to.

   A lead must never mistake a university fee for money paid to Kansas.
3. **Many currencies, one total in NPR.**
   - Each line keeps its own currency (GBP, AUD, USD, CAD, NZD, EUR, NPR).
   - Staff set the exchange rates in the admin by hand, with the date they were set. There is no automatic rate feed in v1: that would mean another outside dependency.
   - When a quote is **sent**, the rates are **copied into the quote**, so its total never changes afterwards.
4. **Sent quotes are locked.** To change one, press **Revise**. This copies it into a new draft. When the draft is sent, it replaces the old version under the **same link**; the old version is marked *superseded* and kept in the history.
5. **We don't invent prices.**
   - Templates hold the structure: which lines appear, in which currency, with what help text.
   - Amounts left blank must be filled before sending.
   - Kansas's own service fees are set once, by a manager, on the Services page.
   - Government fees are **not seeded** with numbers, because they change. Staff enter them, and each line can carry a "source / checked on" note.
6. **The shared link is private but needs no login.**
   - The link is `/q/<token>`, with 32 random bytes.
   - It expires (30 days by default) and can be revoked.
   - Pages are marked `noindex`, are never cached, and send `Referrer-Policy: no-referrer`.
   - The page shows the lead's first name only: no phone, email or staff notes.
   - Students who are signed in also see their quotes in the portal.
7. **Accepting a quote does not create an application by itself.** It sets the quote to *accepted*, sets the interest to *quoted* if it isn't already, sets a follow-up for today for the owner, and shows a "Convert to application" button. A person still checks the documents first.

## 4. Data model: migration `023_quotations.sql`

```sql
-- Kansas's own price for each service (NULL = not priced yet)
ALTER TABLE services ADD COLUMN fee_npr INTEGER CHECK (fee_npr >= 0);

CREATE TABLE exchange_rates (
  currency     TEXT PRIMARY KEY CHECK (currency ~ '^[A-Z]{3}$'),   -- GBP, AUD...
  npr_per_unit NUMERIC(12,4) NOT NULL CHECK (npr_per_unit > 0),
  updated_by   BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Seeded with the currency codes only: GBP, AUD, USD, CAD, NZD, EUR. A manager enters the rates before the first quote can be sent.

CREATE TABLE quote_templates (
  id          BIGSERIAL PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,                 -- "UK Master's package"
  service_id  BIGINT REFERENCES services(id) ON DELETE SET NULL,
  country     TEXT NOT NULL DEFAULT '',
  level       TEXT NOT NULL DEFAULT '',
  intro       TEXT NOT NULL DEFAULT '',
  terms       TEXT NOT NULL DEFAULT '',
  items       JSONB NOT NULL DEFAULT '[]',          -- same shape as quotation_items, amount may be null
  active      BOOLEAN NOT NULL DEFAULT true,
  sort        INT NOT NULL DEFAULT 0,
  created_by  BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE quotations (
  id             BIGSERIAL PRIMARY KEY,
  person_key     TEXT NOT NULL,                     -- same key as enquiries / interests
  interest_id    BIGINT REFERENCES lead_interests(id) ON DELETE SET NULL,
  enquiry_id     BIGINT REFERENCES enquiries(id) ON DELETE SET NULL,
  template_id    BIGINT REFERENCES quote_templates(id) ON DELETE SET NULL,
  title          TEXT NOT NULL,                     -- "Option A: Master's in IT, UK"
  university     TEXT NOT NULL DEFAULT '',
  intake         TEXT NOT NULL DEFAULT '',          -- 'YYYY-MM', like interests
  intro          TEXT NOT NULL DEFAULT '',
  terms          TEXT NOT NULL DEFAULT '',
  status         TEXT NOT NULL DEFAULT 'draft'
                 CHECK (status IN ('draft','sent','viewed','accepted','declined','expired','superseded','revoked')),
  token          TEXT UNIQUE,                       -- set on first send, kept across revisions
  revision       INT NOT NULL DEFAULT 1,
  revision_of    BIGINT REFERENCES quotations(id) ON DELETE SET NULL,
  valid_until    DATE,
  rates          JSONB,                             -- snapshot at send: {"GBP": 171.2, ...}
  rates_on       DATE,
  total_npr      BIGINT,                            -- cached at send (required lines only)
  optional_npr   BIGINT,                            -- cached at send (optional lines)
  sent_at        TIMESTAMPTZ,
  first_viewed_at TIMESTAMPTZ,
  view_count     INT NOT NULL DEFAULT 0,
  responded_at   TIMESTAMPTZ,
  response_note  TEXT NOT NULL DEFAULT '',          -- what the lead typed, max 1000 chars
  created_by     BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX quotations_person_idx   ON quotations (person_key);
CREATE INDEX quotations_interest_idx ON quotations (interest_id);
CREATE INDEX quotations_open_idx     ON quotations (valid_until) WHERE status IN ('sent','viewed');

CREATE TABLE quotation_items (
  id            BIGSERIAL PRIMARY KEY,
  quotation_id  BIGINT NOT NULL REFERENCES quotations(id) ON DELETE CASCADE,
  sort          INT NOT NULL DEFAULT 0,
  kind          TEXT NOT NULL CHECK (kind IN ('kansas','third_party','discount')),
  label         TEXT NOT NULL,                      -- "Tuition, first year"
  paid_to       TEXT NOT NULL DEFAULT '',           -- "University", "UK Home Office"
  note          TEXT NOT NULL DEFAULT '',           -- "Checked on gov.uk, 20 Dec 2026"
  currency      TEXT NOT NULL DEFAULT 'NPR',
  amount        NUMERIC(14,2) NOT NULL CHECK (amount >= 0),  -- discounts are stored positive and subtracted
  optional      BOOLEAN NOT NULL DEFAULT false,     -- e.g. flights, extra IELTS classes
  service_id    BIGINT REFERENCES services(id) ON DELETE SET NULL
);

CREATE TABLE quotation_events (
  id            BIGSERIAL PRIMARY KEY,
  quotation_id  BIGINT NOT NULL REFERENCES quotations(id) ON DELETE CASCADE,
  kind          TEXT NOT NULL,      -- created, sent, viewed, revised, accepted, declined, question, revoked, expired
  detail        TEXT NOT NULL DEFAULT '',
  by_user       BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,   -- NULL = the lead
  at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Permission
INSERT INTO permissions ... 'quotations.manage' → Admin (all), Manager, Counsellor.
```

**Starter templates:** these are seeded *inactive*, with labels and currencies but no amounts:
- UK Master's
- UK Bachelor's
- Australia Master's
- IELTS / PTE classes only

**Totals:**
- `total = Σ kansas + Σ third_party − Σ discount`, counting required lines only.
- Optional lines are shown under the total as "optional extras".
- NPR amounts are rounded to the nearest 100.
- Totals of 1 lakh or more are shown in lakh, as elsewhere in the admin.

**"Delete all their data"** (from Interested Services) also deletes the person's quotations.

## 5. Backend

**Store (`store/quotations.go`)**
- Templates: List, Save and Delete. Delete is refused while a quote uses the template, so archive it instead.
- Rates: List and Set.
- Quotations:
  - `Create`, which can start from a template and an interest. It pre-fills the country, level, intake, university and service fee from the interest, the service and the template.
  - `Update`, for drafts only.
  - `Send`, in a transaction:
    - check that every amount is filled and every currency has a rate;
    - snapshot the rates and cache the totals;
    - create the token, or reuse the previous revision's;
    - mark the previous revision superseded;
    - set the interest to *quoted* (unless it is already converted or dropped) and log that on the interest;
    - log an event.
  - `Revise` copies a sent quote into a new draft with `revision + 1`.
  - `Revoke`.
  - `ByPerson`.
  - `List`, with filters for status, owner, created by, expiring in the next 7 days, and accepted but not yet converted.
- Public:
  - `ByToken`: the current revision, and nothing if revoked.
  - `OtherOptions`: the same person's other sent or viewed quotes that haven't expired.
  - `RecordView`: sets `first_viewed_at` and the status to *viewed* on the first view, and increments `view_count` on every view; views by staff who are signed in are not counted.
  - `Respond`: accept, decline or question, with a note.
- **Expiry job:** this runs in the same daily loop as the visitor-log purge. Quotes that are sent or viewed and past `valid_until` become *expired*.

**API (`api/quotations.go`)**

| Route | Permission |
|---|---|
| `GET/PUT /api/admin/exchange-rates` | GET: quotations.manage · PUT: settings.manage |
| `GET/POST/PUT/DELETE /api/admin/quote-templates[/{id}]` | quotations.manage (GET) · settings.manage (write) |
| `PUT /api/admin/services/{id}` gains `fee_npr` | settings.manage |
| `GET /api/admin/quotations` (+ `export` CSV) | quotations.manage |
| `POST /api/admin/quotations` · `GET/PUT/DELETE /{id}` (delete = drafts only) | quotations.manage |
| `POST /{id}/send` · `/revise` · `/revoke` · `GET /{id}/events` | quotations.manage |
| `GET /api/admin/enquiries/{id}/person` also returns `quotations` | quotations.manage, else they are left out |
| `GET /api/public/quote/{token}` | none; rate limited per IP, `Cache-Control: no-store` |
| `POST /api/public/quote/{token}/respond` | none; rate limited, CSRF-safe JSON, honeypot field, once per minute |
| `GET /api/student/quotes` | student session; matched by person key |

**Notifications:** when a lead accepts, declines or asks a question:
- the interest owner (or the quote's creator) gets a push notification, if Firebase is set up later;
- the dashboard always shows a **"Quote replies"** card.

## 6. Admin screens

1. **"What they want" panel** (on an enquiry): each interest gains a **Quote** button. Its quotes are listed under it as chips showing the title, total, status and "viewed 3×".
2. **Quote editor** (`/admin/quotations/[id]`):
   - Choose a template, or start blank.
   - Line items are grouped *Kansas fees / Paid to others / Discount*, with drag to reorder, currency, amount, optional and note.
   - A live NPR total, and a **budget check**: "✓ within budget (NPR 40 lakh)" or "NPR 3.2 lakh over budget".
   - A **"Fill tuition from university data"** button (UK only). It is marked *unverified estimate* until the university record has `verified_on`.
   - Preview exactly what the lead will see.
   - **Send**, which shows the link and then gives: copy link, WhatsApp (`wa.me/?text=…`), and open the print view.
3. **Quotations list** (`/admin/quotations`):
   - Quick filters: My drafts · Sent, not viewed · Viewed, no reply · Accepted, not converted · Expiring this week.
   - Export to CSV.
4. **Templates** (`/admin/quote-templates`) and **Exchange rates** (`/admin/exchange-rates`), both under *Website / Settings*. Rates older than 14 days are shown in amber with "check the rate".
5. **Services page:** a new "Our fee (NPR)" column.
6. **Plan ahead report:** add quotes sent, acceptance rate, average quote value by service, and how often quotes were over budget.

## 7. What the lead sees: `/q/<token>`

- The Kansas header, "Prepared for Sita · by Ramesh, Kansas Study Consulting", and the valid-until date.
- The option card:
  - Kansas fees;
  - Paid to others (estimates), each with who it is paid to;
  - discount;
  - total in NPR, with each line's original currency;
  - "Rates as of 25 Dec 2026. Fees set by universities and governments can change."
- When the person has other open options, **columns side by side** (stacked on mobile), with the cheapest marked.
- Buttons: **I'd like to go with this option**, **I have a question** (a short text box), and **Not for me**. Then a thank-you message with the counsellor's WhatsApp.
- **Print / Save as PDF** uses a print stylesheet (A4, no navigation, no buttons).
- **Expired or revoked:** "This quote has expired. Contact us for an updated one", plus the contact buttons. No prices are shown.
- Signed-in students see the same cards under **"Your quotes"** in the portal.

## 8. Security and privacy

- Tokens are 32 bytes from `crypto/rand`, base64url. They are looked up by an exact match on an index, so there is no enumeration.
- Public responses include only the first name, the items, the totals, the counsellor's first name and the office WhatsApp. They never include phone, email, notes, budget or staff fields.
- Rate limits:
  - view: 60 per minute per IP;
  - respond: 5 per hour per token.
- **Cloudflare:** check that `/q/*` and `/api/public/quote/*` bypass the Cloudflare cache rule added earlier.
- Quote events are kept with the quote. "Delete all their data" removes them.

## 9. Tests

- **Go:**
  - totals with mixed currencies, optional lines and discounts;
  - send fails without a rate or with a blank amount;
  - the rate snapshot doesn't change when the rates are edited later;
  - a revision keeps the token and the old revision becomes superseded;
  - revoked and expired quotes hide their prices;
  - the public JSON has no private fields;
  - the person-key match for students;
  - permissions: a Receptionist gets 403;
  - accepting sets the follow-up and the interest status.
- **e2e (Playwright, on the test copy):**
  - build a quote from a template;
  - send it;
  - open the link on mobile and accept;
  - check the dashboard card and the history;
  - revise and check that the same link shows the new revision;
  - print view screenshot.
- **Migration:** apply it to a copy of the production database, as for 021 and 022.

## 10. Rollout

1. Build on the `quotations` branch, test as above, and send screenshots.
2. After "go live": back up the database, merge, deploy under the memory cap, and check that `/q/` bypasses the Cloudflare cache.
3. A manager then enters the exchange rates and Kansas service fees, fills in the starter templates, and switches them on.

## 11. Questions for you (suggested defaults in bold)

1. Who can create and send quotes? **Admin, Manager and Counsellor** (not Receptionist).
2. How long is a quote valid by default? **30 days**, changeable per quote.
3. Can counsellors give discounts freely? **Yes, but each discount needs a reason, which is shown in the history**. The alternative is that only a Manager can add a discount.
4. Should the lead see Kansas fees and paid-to-others costs in **one total with separate subtotals**, or Kansas fees only?
5. Which currencies? **GBP, AUD, USD, CAD, NZD and EUR**, plus NPR.
6. Can you give me Kansas's current service fees, or will a manager enter them in the admin? **Enter them in the admin**.
