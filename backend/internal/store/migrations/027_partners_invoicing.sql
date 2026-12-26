-- Partners (universities, colleges, aggregators) and invoicing: commission
-- claims to partners and invoices to students. See docs/plans/partners-invoicing.md.

CREATE TABLE partners (
    id               BIGSERIAL   PRIMARY KEY,
    name             TEXT        NOT NULL,
    kind             TEXT        NOT NULL DEFAULT 'university'
                     CHECK (kind IN ('university', 'college', 'school', 'aggregator', 'other')),
    country          TEXT        NOT NULL DEFAULT '',
    city             TEXT        NOT NULL DEFAULT '',
    website          TEXT        NOT NULL DEFAULT '',
    agreement_start  DATE,
    agreement_end    DATE,
    billing_address  TEXT        NOT NULL DEFAULT '',
    notes            TEXT        NOT NULL DEFAULT '',
    active           BOOLEAN     NOT NULL DEFAULT true,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX partners_name_idx ON partners (lower(name));

CREATE TABLE partner_contacts (
    id          BIGSERIAL PRIMARY KEY,
    partner_id  BIGINT    NOT NULL REFERENCES partners (id) ON DELETE CASCADE,
    name        TEXT      NOT NULL,
    role        TEXT      NOT NULL DEFAULT '',
    email       TEXT      NOT NULL DEFAULT '',
    phone       TEXT      NOT NULL DEFAULT '',
    is_billing  BOOLEAN   NOT NULL DEFAULT false,
    sort        INT       NOT NULL DEFAULT 0
);
CREATE INDEX partner_contacts_partner_idx ON partner_contacts (partner_id);

-- What a partner pays Kansas, from the signed agreement.
CREATE TABLE partner_commissions (
    id             BIGSERIAL     PRIMARY KEY,
    partner_id     BIGINT        NOT NULL REFERENCES partners (id) ON DELETE CASCADE,
    service_id     BIGINT        REFERENCES services (id) ON DELETE SET NULL,   -- NULL: any service
    label          TEXT          NOT NULL,
    basis          TEXT          NOT NULL DEFAULT 'gross' CHECK (basis IN ('gross', 'net')),
    kind           TEXT          NOT NULL CHECK (kind IN ('percent', 'fixed')),
    rate           NUMERIC(12,2) NOT NULL CHECK (rate > 0),
    currency       TEXT          NOT NULL DEFAULT '' CHECK (currency = '' OR currency ~ '^[A-Z]{3}$'),  -- fixed amounts
    trigger_stage  TEXT          NOT NULL DEFAULT 'enrolled'
                   CHECK (trigger_stage IN ('applied', 'offer', 'deposit', 'cas_coe', 'visa_granted', 'departed', 'enrolled')),
    notes          TEXT          NOT NULL DEFAULT '',
    active         BOOLEAN       NOT NULL DEFAULT true,
    created_at     TIMESTAMPTZ   NOT NULL DEFAULT now(),
    CHECK (kind = 'percent' AND rate <= 100 OR kind = 'fixed' AND currency <> '')
);
CREATE INDEX partner_commissions_partner_idx ON partner_commissions (partner_id);

ALTER TABLE applications
    ADD COLUMN partner_id       BIGINT        REFERENCES partners (id) ON DELETE SET NULL,
    ADD COLUMN tuition_fee      NUMERIC(12,2) CHECK (tuition_fee >= 0),
    ADD COLUMN tuition_currency TEXT          NOT NULL DEFAULT '' CHECK (tuition_currency = '' OR tuition_currency ~ '^[A-Z]{3}$');
CREATE INDEX applications_partner_idx ON applications (partner_id);

-- Invoice numbers are given when an invoice is issued, without gaps, per year.
CREATE TABLE invoice_counters (
    year INT PRIMARY KEY,
    last INT NOT NULL DEFAULT 0
);

CREATE TABLE invoices (
    id                 BIGSERIAL     PRIMARY KEY,
    number             TEXT          UNIQUE,                  -- NULL while a draft
    kind               TEXT          NOT NULL CHECK (kind IN ('commission', 'client')),
    partner_id         BIGINT        REFERENCES partners (id) ON DELETE RESTRICT,
    person_key         TEXT          NOT NULL DEFAULT '',
    application_id     BIGINT        REFERENCES applications (id) ON DELETE SET NULL,
    commission_id      BIGINT        REFERENCES partner_commissions (id) ON DELETE SET NULL,
    bill_to            TEXT          NOT NULL DEFAULT '',      -- name and address as printed
    status             TEXT          NOT NULL DEFAULT 'draft'
                       CHECK (status IN ('draft', 'issued', 'part_paid', 'paid', 'void')),
    currency           TEXT          NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    issue_date         DATE,
    due_date           DATE,
    tax_label          TEXT          NOT NULL DEFAULT '',
    tax_percent        NUMERIC(5,2)  NOT NULL DEFAULT 0 CHECK (tax_percent >= 0 AND tax_percent <= 50),
    subtotal           NUMERIC(14,2) NOT NULL DEFAULT 0,
    discount           NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (discount >= 0),
    tax                NUMERIC(14,2) NOT NULL DEFAULT 0,
    total              NUMERIC(14,2) NOT NULL DEFAULT 0,
    paid               NUMERIC(14,2) NOT NULL DEFAULT 0,
    notes              TEXT          NOT NULL DEFAULT '',      -- printed
    internal_note      TEXT          NOT NULL DEFAULT '',      -- staff only
    void_reason        TEXT          NOT NULL DEFAULT '',
    emailed_at         TIMESTAMPTZ,
    reminded_at        TIMESTAMPTZ,
    created_by         BIGINT        REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ   NOT NULL DEFAULT now(),
    CHECK (kind = 'commission' AND partner_id IS NOT NULL OR kind = 'client' AND person_key <> ''),
    CHECK (status = 'draft' OR number IS NOT NULL AND issue_date IS NOT NULL)
);
CREATE INDEX invoices_partner_idx     ON invoices (partner_id);
CREATE INDEX invoices_person_idx      ON invoices (person_key);
CREATE INDEX invoices_application_idx ON invoices (application_id);
CREATE INDEX invoices_open_idx        ON invoices (due_date) WHERE status IN ('issued', 'part_paid');

CREATE TABLE invoice_items (
    id          BIGSERIAL     PRIMARY KEY,
    invoice_id  BIGINT        NOT NULL REFERENCES invoices (id) ON DELETE CASCADE,
    sort        INT           NOT NULL DEFAULT 0,
    description TEXT          NOT NULL,
    quantity    NUMERIC(10,2) NOT NULL DEFAULT 1 CHECK (quantity > 0),
    unit_amount NUMERIC(14,2) NOT NULL,
    amount      NUMERIC(14,2) NOT NULL
);
CREATE INDEX invoice_items_invoice_idx ON invoice_items (invoice_id);

CREATE TABLE invoice_payments (
    id          BIGSERIAL     PRIMARY KEY,
    invoice_id  BIGINT        NOT NULL REFERENCES invoices (id) ON DELETE CASCADE,
    amount      NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    paid_on     DATE          NOT NULL,
    method      TEXT          NOT NULL DEFAULT '' CHECK (method IN ('', 'bank', 'cash', 'card', 'wallet', 'other')),
    reference   TEXT          NOT NULL DEFAULT '',
    created_by  BIGINT        REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ   NOT NULL DEFAULT now()
);
CREATE INDEX invoice_payments_invoice_idx ON invoice_payments (invoice_id);

-- Planned student payments for an application (e.g. "second instalment at Offer").
CREATE TABLE invoice_schedules (
    id              BIGSERIAL     PRIMARY KEY,
    application_id  BIGINT        NOT NULL REFERENCES applications (id) ON DELETE CASCADE,
    description     TEXT          NOT NULL,
    amount          NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    currency        TEXT          NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    due_stage       TEXT          NOT NULL DEFAULT '' CHECK (due_stage = '' OR due_stage IN
                    ('documents', 'applied', 'offer', 'deposit', 'cas_coe', 'visa_lodged', 'visa_granted', 'ready_to_fly', 'departed', 'enrolled')),
    due_on          DATE,
    invoice_id      BIGINT        REFERENCES invoices (id) ON DELETE SET NULL,
    created_by      BIGINT        REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT now(),
    CHECK (due_stage <> '' OR due_on IS NOT NULL)
);
CREATE INDEX invoice_schedules_app_idx ON invoice_schedules (application_id);

CREATE TABLE invoice_events (
    id         BIGSERIAL   PRIMARY KEY,
    invoice_id BIGINT      NOT NULL REFERENCES invoices (id) ON DELETE CASCADE,
    at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    by_user    BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    field      TEXT        NOT NULL,
    old_value  TEXT        NOT NULL DEFAULT '',
    new_value  TEXT        NOT NULL DEFAULT ''
);
CREATE INDEX invoice_events_idx ON invoice_events (invoice_id, at);

-- Permissions: Manager manages partners and invoices; Counsellors see partners
-- and can link an application to one. Admin has '*'.
UPDATE admin_roles SET permissions = permissions || ARRAY['partners.manage', 'invoices.manage'], updated_at = now()
 WHERE name = 'Manager' AND NOT 'invoices.manage' = ANY (permissions);
UPDATE admin_roles SET permissions = array_append(permissions, 'partners.view'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor') AND NOT 'partners.view' = ANY (permissions);
