# Partners and commission invoicing

Feature 1 of the Agentcis gap list. Kansas earns commission from universities and colleges
and charges students service fees. Until now neither was recorded in the admin panel.

## What staff get

- **Partners** (`/admin/partners`): universities, colleges, schools and aggregators, with
  - country, city and website;
  - agreement dates (the list flags agreements that have ended or end within 60 days);
  - billing address and contacts (one or more marked "Invoices": they receive emailed invoices);
  - **commission rates** from the signed agreement:
    - a percentage of the first-year tuition fee, or a fixed amount;
    - gross or net;
    - for one service or any service;
    - the stage at which it can be claimed (default Enrolled).
- **On each application**, a "Partner and money" panel:
  - the partner, the first-year tuition fee and its currency;
  - the expected commission, and whether it is still waiting, ready to invoice or already invoiced;
  - planned student payments (for example "Service fee, second half"), due at a stage or on a date;
  - the application's invoices.
- **Invoices** (`/admin/invoices`):
  - tiles: owed to Kansas, overdue, received in the last 30 days (each by currency), and drafts;
  - **Ready to invoice**: commissions whose stage has been reached and that have no invoice
    (other than a void one), plus planned student payments now due. "Make draft" fills in the
    partner's billing address, a line describing the student, course and intake, and the amount;
  - drafts can be edited freely: lines, discount, tax name and % (staff type the tax: no rate is
    assumed), notes and an internal note;
  - **Issue** gives the number `PREFIX-YEAR-0001`, with no gaps. After that the invoice cannot be
    edited, only voided (with a reason, and only while it has no payments). A voided number is never reused;
  - **Payments** (amount, date, method, reference) move the invoice to Part paid or Paid. A payment
    can be removed to correct a mistake. Both are kept in the history;
  - **Print / PDF**: a clean printable page with company details, PAN/VAT number and bank details;
  - **Email**: a plain-text copy to the billing contact or the student, when SMTP is set up;
  - settings: number prefix, PAN/VAT number, payment term in days, bank details, footer.
- **Morning email** to Managers (08:00–14:00 Nepal time, once a day, only when there is something
  to report): the number of overdue invoices with the amounts, and how many items are ready to invoice.

## Who can do what

| Permission | Default roles | Allows |
|---|---|---|
| partners.view | Manager, Counsellor | See partners and link applications to them (no rates, no amounts) |
| partners.manage | Manager | Add and edit partners, contacts and commission rates |
| invoices.manage | Manager | Everything under Invoices; planned payments |

Admin holds all three. Counsellors can set the partner and tuition fee on an application
but never see commission rates or invoices.

## Data (migration 027)

- `partners`, `partner_contacts`, `partner_commissions`;
- `applications.partner_id`, `tuition_fee` and `tuition_currency`;
- `invoices`, `invoice_items`, `invoice_payments`, `invoice_events`, `invoice_counters`
  (yearly gapless numbering) and `invoice_schedules` (planned student payments).

"Ready to invoice" is worked out when the page is opened, from stages and rules. Nothing is
queued, so changing a rate or a stage is reflected straight away.

## Not included (later, if wanted)

- Multi-year commission (second-year claims): add a second rule and invoice it by hand for now.
- Currency conversion of totals: amounts are always shown per currency.
- Bulk commission statements (several students on one invoice): add lines to a draft by hand.
