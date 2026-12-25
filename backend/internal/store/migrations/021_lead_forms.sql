-- Lead forms: forms staff build in the admin panel, shared as a link, QR code
-- or embed. Submissions are enquiries (source 'form'). Every enquiry also
-- records where the visitor came from (campaign tag, UTM, referrer).
CREATE TABLE lead_forms (
    id              BIGSERIAL   PRIMARY KEY,
    slug            TEXT        NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,60}$'),
    name            TEXT        NOT NULL,
    title           TEXT        NOT NULL,
    intro           TEXT        NOT NULL DEFAULT '',
    fields          JSONB       NOT NULL DEFAULT '[]',
    submit_label    TEXT        NOT NULL DEFAULT 'Submit',
    success_message TEXT        NOT NULL DEFAULT 'Thank you! A counsellor will contact you soon.',
    default_source  TEXT        NOT NULL DEFAULT '',
    active          BOOLEAN     NOT NULL DEFAULT true,
    created_by      BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE enquiries DROP CONSTRAINT enquiries_source_check;
ALTER TABLE enquiries ADD CONSTRAINT enquiries_source_check
    CHECK (source IN ('contact', 'visa', 'visa-check', 'popup', 'form'));
ALTER TABLE enquiries
    ADD COLUMN form_id       BIGINT REFERENCES lead_forms (id) ON DELETE SET NULL,
    ADD COLUMN campaign      TEXT NOT NULL DEFAULT '',
    ADD COLUMN utm_source    TEXT NOT NULL DEFAULT '',
    ADD COLUMN utm_medium    TEXT NOT NULL DEFAULT '',
    ADD COLUMN utm_campaign  TEXT NOT NULL DEFAULT '',
    ADD COLUMN referrer_host TEXT NOT NULL DEFAULT '',
    ADD COLUMN landing_path  TEXT NOT NULL DEFAULT '',
    ADD COLUMN channel       TEXT NOT NULL DEFAULT '';
CREATE INDEX enquiries_form_id_idx ON enquiries (form_id);
CREATE INDEX enquiries_campaign_idx ON enquiries (campaign) WHERE campaign <> '';

-- Starter forms, switched off until staff review and turn them on.
INSERT INTO lead_forms (slug, name, title, intro, fields, submit_label, default_source, active) VALUES
('seminar', 'Seminar sign-up', 'Register your interest',
 'Leave your details and a Kansas counsellor will call you after the seminar.',
 '[{"key":"name","type":"text","label":"Full name","required":true},
   {"key":"phone","type":"phone","label":"Phone number","required":true},
   {"key":"email","type":"email","label":"Email","required":false},
   {"key":"country","type":"select","preset":"country","label":"Country you want to study in","required":false},
   {"key":"study_level","type":"select","preset":"level","label":"Study level","required":false},
   {"key":"intake","type":"select","preset":"intake","label":"When do you want to start?","required":false},
   {"key":"english_test","type":"select","preset":"english","label":"IELTS / PTE score","required":false}]',
 'Register', 'seminar', false),
('social', 'Social media campaign', 'Free study abroad counselling',
 'Tell us what you want to study and we''ll call you back within 24 hours.',
 '[{"key":"name","type":"text","label":"Full name","required":true},
   {"key":"phone","type":"phone","label":"Phone / WhatsApp","required":true},
   {"key":"email","type":"email","label":"Email","required":false},
   {"key":"country","type":"select","preset":"country","label":"Country you want to study in","required":true},
   {"key":"course","type":"text","preset":"course","label":"Course or subject","required":false},
   {"key":"message","type":"textarea","label":"Anything else?","required":false}]',
 'Get free counselling', 'social', false),
('walk-in', 'Walk-in / office visit', 'Welcome to Kansas',
 'Please fill this in while you wait. A counsellor will be with you shortly.',
 '[{"key":"name","type":"text","label":"Full name","required":true},
   {"key":"phone","type":"phone","label":"Phone number","required":true},
   {"key":"email","type":"email","label":"Email","required":false},
   {"key":"country","type":"select","preset":"country","label":"Country you want to study in","required":false},
   {"key":"qualification","type":"select","preset":"qualification","label":"Highest qualification","required":false},
   {"key":"score","type":"text","label":"GPA or percentage","required":false},
   {"key":"english_test","type":"select","preset":"english","label":"IELTS / PTE score","required":false},
   {"key":"heard_from","type":"select","label":"How did you hear about us?","required":false,
    "options":["Facebook","Instagram","TikTok","YouTube","Google search","Friend or family","Walked past the office","Other"]}]',
 'Submit', 'walk-in', false);
