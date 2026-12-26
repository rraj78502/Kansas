-- Quotations: cost estimates for a lead, built from templates, shared by a
-- private link. See docs/plans/quotations.md.

-- Kansas's own price for each service (NULL = not priced yet).
ALTER TABLE services ADD COLUMN fee_npr INTEGER CHECK (fee_npr >= 0);

-- Set by hand in the admin. A quote copies them when it is sent.
CREATE TABLE exchange_rates (
    currency     TEXT          PRIMARY KEY CHECK (currency ~ '^[A-Z]{3}$'),
    npr_per_unit NUMERIC(12,4) CHECK (npr_per_unit > 0),   -- NULL until a manager enters it
    sort         INT           NOT NULL DEFAULT 0,
    updated_by   BIGINT        REFERENCES admin_users (id) ON DELETE SET NULL,
    updated_at   TIMESTAMPTZ   NOT NULL DEFAULT now()
);
INSERT INTO exchange_rates (currency, sort) VALUES
    ('GBP', 1), ('AUD', 2), ('USD', 3), ('CAD', 4), ('NZD', 5), ('EUR', 6);

CREATE TABLE quote_templates (
    id          BIGSERIAL   PRIMARY KEY,
    name        TEXT        NOT NULL UNIQUE,
    service_id  BIGINT      REFERENCES services (id) ON DELETE SET NULL,
    country     TEXT        NOT NULL DEFAULT '',
    study_level TEXT        NOT NULL DEFAULT '',
    intro       TEXT        NOT NULL DEFAULT '',
    terms       TEXT        NOT NULL DEFAULT '',
    items       JSONB       NOT NULL DEFAULT '[]',   -- [{kind,label,paidTo,note,currency,amount|null,optional,serviceId}]
    active      BOOLEAN     NOT NULL DEFAULT true,
    sort        INT         NOT NULL DEFAULT 0,
    created_by  BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE quotations (
    id              BIGSERIAL   PRIMARY KEY,
    person_key      TEXT        NOT NULL,
    interest_id     BIGINT      REFERENCES lead_interests (id) ON DELETE SET NULL,
    enquiry_id      BIGINT      REFERENCES enquiries (id) ON DELETE SET NULL,
    template_id     BIGINT      REFERENCES quote_templates (id) ON DELETE SET NULL,
    title           TEXT        NOT NULL,
    university      TEXT        NOT NULL DEFAULT '',
    intake          DATE,
    intro           TEXT        NOT NULL DEFAULT '',
    terms           TEXT        NOT NULL DEFAULT '',
    status          TEXT        NOT NULL DEFAULT 'draft'
                    CHECK (status IN ('draft', 'sent', 'viewed', 'accepted', 'declined', 'expired', 'superseded', 'revoked')),
    token           TEXT,       -- set on first send, shared by all revisions
    revision        INT         NOT NULL DEFAULT 1,
    revision_of     BIGINT      REFERENCES quotations (id) ON DELETE SET NULL,
    valid_until     DATE,
    rates           JSONB,      -- {"GBP": 171.2, ...} copied when sent
    rates_on        DATE,
    total_npr       BIGINT,
    optional_npr    BIGINT,
    sent_at         TIMESTAMPTZ,
    first_viewed_at TIMESTAMPTZ,
    view_count      INT         NOT NULL DEFAULT 0,
    responded_at    TIMESTAMPTZ,
    response        TEXT        NOT NULL DEFAULT '' CHECK (response IN ('', 'accepted', 'declined', 'question')),
    response_note   TEXT        NOT NULL DEFAULT '',
    reply_handled   BOOLEAN     NOT NULL DEFAULT false,   -- staff have dealt with the lead's reply
    created_by      BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    sent_by         BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX quotations_person_idx   ON quotations (person_key);
CREATE INDEX quotations_interest_idx ON quotations (interest_id);
CREATE INDEX quotations_token_idx    ON quotations (token) WHERE token IS NOT NULL;
CREATE INDEX quotations_open_idx     ON quotations (valid_until) WHERE status IN ('sent', 'viewed');
-- Only one live revision per link.
CREATE UNIQUE INDEX quotations_live_token_idx ON quotations (token)
    WHERE token IS NOT NULL AND status NOT IN ('superseded', 'draft');

CREATE TABLE quotation_items (
    id           BIGSERIAL     PRIMARY KEY,
    quotation_id BIGINT        NOT NULL REFERENCES quotations (id) ON DELETE CASCADE,
    sort         INT           NOT NULL DEFAULT 0,
    kind         TEXT          NOT NULL CHECK (kind IN ('kansas', 'third_party', 'discount')),
    label        TEXT          NOT NULL,
    paid_to      TEXT          NOT NULL DEFAULT '',
    note         TEXT          NOT NULL DEFAULT '',
    currency     TEXT          NOT NULL DEFAULT 'NPR' CHECK (currency ~ '^[A-Z]{3}$'),
    amount       NUMERIC(14,2) CHECK (amount >= 0),   -- NULL while a draft still needs it
    optional     BOOLEAN       NOT NULL DEFAULT false,
    service_id   BIGINT        REFERENCES services (id) ON DELETE SET NULL
);
CREATE INDEX quotation_items_quote_idx ON quotation_items (quotation_id, sort);

-- Same shape as the interest and application histories. by_user NULL = the lead or the system.
CREATE TABLE quotation_events (
    id           BIGSERIAL   PRIMARY KEY,
    quotation_id BIGINT      NOT NULL REFERENCES quotations (id) ON DELETE CASCADE,
    at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    by_user      BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    field        TEXT        NOT NULL,
    old_value    TEXT        NOT NULL DEFAULT '',
    new_value    TEXT        NOT NULL DEFAULT ''
);
CREATE INDEX quotation_events_idx ON quotation_events (quotation_id, at);

-- Starter templates: structure only, no amounts, switched off until a manager fills them in.
INSERT INTO quote_templates (name, service_id, country, study_level, intro, terms, items, active, sort) VALUES
('UK Master''s', (SELECT id FROM services WHERE name = 'Student Visa'), 'UK', 'Master''s',
 'Here is our estimate for studying a Master''s in the UK.',
 'Kansas fees are fixed. Amounts paid to others are estimates and are set by the university and the UK government; they can change.',
 '[{"kind":"kansas","label":"Student Visa service","currency":"NPR","amount":null,"serviceName":"Student Visa"},
   {"kind":"third_party","label":"Tuition fee, first year","paidTo":"University","currency":"GBP","amount":null},
   {"kind":"third_party","label":"Student visa application fee","paidTo":"UK Home Office","currency":"GBP","amount":null},
   {"kind":"third_party","label":"Immigration health surcharge","paidTo":"UK Home Office","currency":"GBP","amount":null},
   {"kind":"third_party","label":"Living costs to show (9 months)","paidTo":"Your own bank account","currency":"GBP","amount":null,"note":"Shown in your account, not paid to anyone"},
   {"kind":"third_party","label":"Flight to the UK","paidTo":"Airline","currency":"NPR","amount":null,"optional":true}]',
 false, 1),
('UK Bachelor''s', (SELECT id FROM services WHERE name = 'Student Visa'), 'UK', 'Bachelor''s',
 'Here is our estimate for studying a Bachelor''s in the UK.',
 'Kansas fees are fixed. Amounts paid to others are estimates and are set by the university and the UK government; they can change.',
 '[{"kind":"kansas","label":"Student Visa service","currency":"NPR","amount":null,"serviceName":"Student Visa"},
   {"kind":"third_party","label":"Tuition fee, first year","paidTo":"University","currency":"GBP","amount":null},
   {"kind":"third_party","label":"Student visa application fee","paidTo":"UK Home Office","currency":"GBP","amount":null},
   {"kind":"third_party","label":"Immigration health surcharge","paidTo":"UK Home Office","currency":"GBP","amount":null},
   {"kind":"third_party","label":"Living costs to show (9 months)","paidTo":"Your own bank account","currency":"GBP","amount":null,"note":"Shown in your account, not paid to anyone"},
   {"kind":"third_party","label":"Flight to the UK","paidTo":"Airline","currency":"NPR","amount":null,"optional":true}]',
 false, 2),
('Australia Master''s', (SELECT id FROM services WHERE name = 'Student Visa'), 'Australia', 'Master''s',
 'Here is our estimate for studying a Master''s in Australia.',
 'Kansas fees are fixed. Amounts paid to others are estimates and are set by the university and the Australian government; they can change.',
 '[{"kind":"kansas","label":"Student Visa service","currency":"NPR","amount":null,"serviceName":"Student Visa"},
   {"kind":"third_party","label":"Tuition fee, first year","paidTo":"University","currency":"AUD","amount":null},
   {"kind":"third_party","label":"Student visa application charge","paidTo":"Department of Home Affairs","currency":"AUD","amount":null},
   {"kind":"third_party","label":"Overseas Student Health Cover","paidTo":"Insurer","currency":"AUD","amount":null},
   {"kind":"third_party","label":"Living costs to show (12 months)","paidTo":"Your own bank account","currency":"AUD","amount":null,"note":"Shown in your account, not paid to anyone"},
   {"kind":"third_party","label":"Flight to Australia","paidTo":"Airline","currency":"NPR","amount":null,"optional":true}]',
 false, 3),
('IELTS / PTE classes', (SELECT id FROM services WHERE name = 'IELTS / PTE Classes'), '', '',
 'Here is our estimate for English test preparation.',
 'Class fees are fixed. The test fee is set by the test provider and can change.',
 '[{"kind":"kansas","label":"IELTS / PTE classes","currency":"NPR","amount":null,"serviceName":"IELTS / PTE Classes"},
   {"kind":"third_party","label":"Test fee","paidTo":"Test provider","currency":"NPR","amount":null}]',
 false, 4);

-- New permission: build and send quotations. Manager and Counsellor get it; Admin has '*'.
UPDATE admin_roles SET permissions = array_append(permissions, 'quotations.manage'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor') AND NOT 'quotations.manage' = ANY (permissions);
