-- Application documents: what each application needs, students' uploads and staff review.
-- See docs/plans/application-documents.md.

CREATE TABLE document_types (
    id         BIGSERIAL PRIMARY KEY,
    key        TEXT    NOT NULL UNIQUE CHECK (key ~ '^[a-z0-9][a-z0-9_-]{1,40}$'),
    name       TEXT    NOT NULL,
    help       TEXT    NOT NULL DEFAULT '',
    max_files  INT     NOT NULL DEFAULT 3 CHECK (max_files BETWEEN 1 AND 10),
    active     BOOLEAN NOT NULL DEFAULT true,
    sort       INT     NOT NULL DEFAULT 0
);

-- One checklist per country (optionally per service). Off until staff have reviewed it.
CREATE TABLE document_checklists (
    id          BIGSERIAL   PRIMARY KEY,
    country     TEXT        NOT NULL,
    service_id  BIGINT      REFERENCES services (id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    source_url  TEXT        NOT NULL DEFAULT '',
    checked_on  DATE,
    active      BOOLEAN     NOT NULL DEFAULT false,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX document_checklists_scope_idx ON document_checklists (kansas_country(country), COALESCE(service_id, 0));

-- The active checklist for an application: a service-specific one wins over the country-wide one.
CREATE FUNCTION kansas_app_checklist(app_country TEXT, app_service BIGINT) RETURNS BIGINT LANGUAGE sql STABLE AS $$
    SELECT id FROM document_checklists
     WHERE active AND kansas_country(country) = kansas_country(app_country) AND (service_id IS NULL OR service_id = app_service)
     ORDER BY service_id NULLS LAST LIMIT 1
$$;

-- stage: the stage during which the document is collected. Moving an application past
-- that stage needs it approved (or marked not needed) when required.
CREATE TABLE document_checklist_items (
    checklist_id BIGINT  NOT NULL REFERENCES document_checklists (id) ON DELETE CASCADE,
    type_id      BIGINT  NOT NULL REFERENCES document_types (id),
    stage        TEXT    NOT NULL CHECK (stage IN ('documents', 'applied', 'offer', 'deposit', 'cas_coe', 'visa_lodged',
                                                   'visa_granted', 'ready_to_fly', 'departed')),
    required     BOOLEAN NOT NULL DEFAULT true,
    note         TEXT    NOT NULL DEFAULT '',
    sort         INT     NOT NULL DEFAULT 0,
    PRIMARY KEY (checklist_id, type_id)
);

-- The files. They belong to the person, so one passport serves all their applications.
CREATE TABLE person_documents (
    id                BIGSERIAL   PRIMARY KEY,
    person_key        TEXT        NOT NULL,
    type_id           BIGINT      NOT NULL REFERENCES document_types (id),
    file_name         TEXT        NOT NULL,
    stored_name       TEXT        NOT NULL UNIQUE,
    content_type      TEXT        NOT NULL,
    size_bytes        BIGINT      NOT NULL,
    sha256            TEXT        NOT NULL,
    uploaded_by_staff BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,   -- NULL = the student
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX person_documents_person_idx ON person_documents (person_key, type_id);

-- Review status per application and document type. A missing row means "missing".
CREATE TABLE application_documents (
    application_id BIGINT      NOT NULL REFERENCES applications (id) ON DELETE CASCADE,
    type_id        BIGINT      NOT NULL REFERENCES document_types (id),
    status         TEXT        NOT NULL DEFAULT 'missing'
                   CHECK (status IN ('missing', 'uploaded', 'approved', 'rejected', 'not_needed')),
    reason         TEXT        NOT NULL DEFAULT '',
    reviewed_by    BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    reviewed_at    TIMESTAMPTZ,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (application_id, type_id)
);
CREATE INDEX application_documents_review_idx ON application_documents (status) WHERE status = 'uploaded';

-- Who opened which file (kept a year).
CREATE TABLE document_access_log (
    id          BIGSERIAL   PRIMARY KEY,
    document_id BIGINT      NOT NULL,
    by_user     BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    by_student  BOOLEAN     NOT NULL DEFAULT false,
    at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX document_access_log_at_idx ON document_access_log (at);

-- Reminder bookkeeping: when we last emailed the student about an application.
ALTER TABLE applications ADD COLUMN documents_reminded_at TIMESTAMPTZ;

INSERT INTO document_types (key, name, help, max_files, sort) VALUES
('passport',       'Passport',                              'The photo page. Add pages with earlier visas if you have them.', 3, 10),
('academics',      'Academic certificates and transcripts', 'SEE, +2 and degree certificates and transcripts. Add translations if they are not in English.', 10, 20),
('english_test',   'English test result',                   'Your IELTS, PTE, TOEFL or other test report.', 2, 30),
('sop',            'Statement of purpose', '', 2, 40),
('cv',             'CV', '', 1, 50),
('references',     'Recommendation letters', '', 4, 60),
('offer_letter',   'Offer letter',                          'The offer from your university.', 2, 70),
('deposit_receipt','Tuition deposit receipt', '', 3, 80),
('bank_statement', 'Bank statement or loan letter',         'The statements or loan letter showing the money for your visa.', 6, 90),
('sponsor_docs',   'Sponsor documents',                     'If someone else is paying: proof of your relationship and their income.', 8, 100),
('cas_coe',        'CAS / CoE',                             'Your Confirmation of Acceptance for Studies (UK) or Confirmation of Enrolment (Australia).', 2, 110),
('tb_test',        'TB test certificate', '', 2, 120),
('gs_statement',   'Genuine Student answers',               'Your own answers about your study plans.', 2, 130),
('health_cover',   'Health cover (OSHC)', '', 2, 140),
('health_exam',    'Health examination',                    'Only if you are asked for one.', 3, 150),
('police_cert',    'Police certificate',                    'Only if you are asked for one.', 2, 160),
('atas',           'ATAS certificate',                      'Only if your course needs one.', 2, 170),
('other',          'Other',                                 'Anything your counsellor asks for.', 10, 999);

-- Starter checklists from the existing visa checklists (lib/checklists.ts). Off until reviewed.
INSERT INTO document_checklists (country, name, source_url) VALUES
('United Kingdom', 'UK Student visa', 'https://www.gov.uk/student-visa/documents-youll-need-to-apply'),
('Australia', 'Australia Student visa (subclass 500)', 'https://immi.homeaffairs.gov.au/visas/getting-a-visa/visa-listing/student-500');

INSERT INTO document_checklist_items (checklist_id, type_id, stage, required, note, sort)
SELECT c.id, t.id, x.stage, x.required, x.note, x.sort
FROM (VALUES
    ('United Kingdom', 'passport',        'documents', true,  'With a blank page for your visa.', 10),
    ('United Kingdom', 'academics',       'documents', true,  '', 20),
    ('United Kingdom', 'english_test',    'documents', true,  'The test your university accepts.', 30),
    ('United Kingdom', 'sop',             'documents', false, '', 40),
    ('United Kingdom', 'cv',              'documents', false, '', 50),
    ('United Kingdom', 'offer_letter',    'offer',     true,  '', 60),
    ('United Kingdom', 'deposit_receipt', 'deposit',   true,  '', 70),
    ('United Kingdom', 'bank_statement',  'deposit',   true,  'Held for 28 days in a row.', 80),
    ('United Kingdom', 'sponsor_docs',    'deposit',   false, 'If someone else is paying.', 90),
    ('United Kingdom', 'cas_coe',         'cas_coe',   true,  '', 100),
    ('United Kingdom', 'tb_test',         'cas_coe',   true,  'From an approved clinic.', 110),
    ('United Kingdom', 'atas',            'cas_coe',   false, 'Only if your course needs one.', 120),
    ('Australia',      'passport',        'documents', true,  '', 10),
    ('Australia',      'academics',       'documents', true,  '', 20),
    ('Australia',      'english_test',    'documents', true,  '', 30),
    ('Australia',      'offer_letter',    'offer',     true,  '', 40),
    ('Australia',      'deposit_receipt', 'deposit',   true,  '', 50),
    ('Australia',      'cas_coe',         'cas_coe',   true,  '', 60),
    ('Australia',      'bank_statement',  'cas_coe',   true,  'Tuition, living costs and travel.', 70),
    ('Australia',      'gs_statement',    'cas_coe',   true,  '', 80),
    ('Australia',      'health_cover',    'cas_coe',   true,  '', 90),
    ('Australia',      'health_exam',     'visa_lodged', false, 'If asked.', 100),
    ('Australia',      'police_cert',     'visa_lodged', false, 'If asked.', 110)
) AS x (country, type_key, stage, required, note, sort)
JOIN document_checklists c ON c.country = x.country
JOIN document_types t ON t.key = x.type_key;

-- Permissions: view and manage for Manager and Counsellor; override for Manager (Admin has '*').
UPDATE admin_roles SET permissions = array_append(permissions, 'documents.view'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor') AND NOT 'documents.view' = ANY (permissions);
UPDATE admin_roles SET permissions = array_append(permissions, 'documents.manage'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor') AND NOT 'documents.manage' = ANY (permissions);
UPDATE admin_roles SET permissions = array_append(permissions, 'documents.override'), updated_at = now()
 WHERE name = 'Manager' AND NOT 'documents.override' = ANY (permissions);
