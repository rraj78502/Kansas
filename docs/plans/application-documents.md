# Plan: Application documents

Status: proposed, waiting for approval · Branch: `application-documents` · Written 2026-12-26
Related: [Interested Services](interested-services.md) (applications and stages) and [Pre-departure](pre-departure.md) (the same pattern of a checklist per country with student ticks).

## 1. Goal

Make sure no application moves forward without the right documents, and let students send them without WhatsApp or email attachments.

- **Staff** see, on each application:
  - which documents the current stage needs;
  - which ones have arrived, been approved, or need a new copy.
- **Students** upload documents from the portal, on their phone, and see what's still missing and why a document was sent back.
- **A stage can't move forward** while required documents are missing, unless a Manager overrides it and writes a reason.
- **Reminders** go to students about missing documents and to counsellors about documents waiting for review.

The Agentcis page was the prompt for this. We do not copy its text or design.

## 2. What exists today

| Piece | Today | Gap |
|---|---|---|
| `lib/checklists.ts` and `/tools/document-checklist` | UK and AU visa checklists grouped by stage, with GOV.UK and Home Affairs sources; students' ticks are saved in `checklist_progress` | Written in code; not linked to an application; staff can't see it; ticks are not files |
| `applications` (022, 024) | Stages documents … enrolled; history | No documents; no checks before a stage change |
| Admin **Files** (`files.go`) | A private, chunked file store for staff | Not linked to a person; students can't upload; not in the backup |
| Uploads (`/api/uploads`) | Public website images | Public. **Must never** hold student documents |
| Email (`notify.Mailer`) | Enquiry notifications | SMTP not set up yet; no reminders |
| Pre-departure (024) | Tasks per country, ticks by students or staff, readiness % | The same pattern, but for tasks rather than files |

## 3. Key design decisions

1. **Documents belong to the person, and checklists belong to the application.**
   - A passport uploaded once can be used for both a UK and an Australian application of the same student. Files are keyed by `person_key`.
   - Each application has its own list of documents it needs.
2. **Document types and checklists are managed in the admin.**
   - Types: passport, academic transcript, English test, bank statement, and so on.
   - Checklists: for each country, which types are needed at which stage, required or optional, each with an official source link.
   - The first UK and AU checklists come from the existing `lib/checklists.ts` items, so no new facts are invented. Staff review them before switching them on.
3. **Each requirement has its own status**: missing → uploaded (waiting for review) → approved, or → needs a new copy (with a reason the student sees). A requirement can also be marked **not needed** for this student, with a note. Example: the ATAS certificate for a course that doesn't need one.
4. **Stage gate.** Moving an application *into* a stage needs every required document of the stages before it to be **approved** or **not needed**.
   - The API refuses the change and lists what's missing.
   - Someone with `documents.override` (Manager, Admin) can force it with a reason, which is written to the history.
5. **Files are private and stored safely.**
   - Stored outside the website folder, in `DOCS_DIR` (for example `/var/lib/kansas/documents`), under random names.
   - Served only through an authorised API route, always as a download (`Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, `Cache-Control: no-store`), never from `/api/uploads`.
   - Allowed formats: PDF, JPG, PNG, HEIC. The type is checked from the file's first bytes, not only its name. Limit 15 MB a file, and 300 MB per person.
   - **No public links, ever.**
6. **Who sees what.**
   - Students see only their own documents.
   - Staff need the new `documents.view` permission to open a file, and `documents.manage` to approve, reject or upload. Opening a file is logged.
   - Receptionists get neither by default.
7. **Deleting.**
   - "Delete all their data" deletes the person's files from disk too.
   - A student can remove a file that hasn't been approved yet. Approved files can only be removed by staff, so a record remains.

## 4. Data model: migration `025_application_documents.sql`

```sql
CREATE TABLE document_types (
  id          BIGSERIAL PRIMARY KEY,
  key         TEXT NOT NULL UNIQUE,          -- stable, e.g. 'passport'
  name        TEXT NOT NULL,                 -- "Passport"
  help        TEXT NOT NULL DEFAULT '',      -- what to upload: "The photo page and any visa pages"
  max_files   INT  NOT NULL DEFAULT 3,       -- e.g. several pages of a transcript
  active      BOOLEAN NOT NULL DEFAULT true,
  sort        INT NOT NULL DEFAULT 0
);

CREATE TABLE document_checklists (           -- one per country (and optionally service)
  id          BIGSERIAL PRIMARY KEY,
  country     TEXT NOT NULL,                 -- compared with kansas_country()
  service_id  BIGINT REFERENCES services(id) ON DELETE CASCADE,   -- NULL = any service
  name        TEXT NOT NULL,                 -- "UK Student visa"
  source_url  TEXT NOT NULL DEFAULT '',
  checked_on  DATE,
  active      BOOLEAN NOT NULL DEFAULT false -- staff switch it on after review
);

CREATE TABLE document_checklist_items (
  checklist_id BIGINT NOT NULL REFERENCES document_checklists(id) ON DELETE CASCADE,
  type_id      BIGINT NOT NULL REFERENCES document_types(id),
  stage        TEXT NOT NULL,               -- the stage this is needed for (an application stage)
  required     BOOLEAN NOT NULL DEFAULT true,
  note         TEXT NOT NULL DEFAULT '',    -- "Held for 28 days in a row"
  sort         INT NOT NULL DEFAULT 0,
  PRIMARY KEY (checklist_id, type_id)
);

CREATE TABLE person_documents (             -- the files
  id           BIGSERIAL PRIMARY KEY,
  person_key   TEXT NOT NULL,
  type_id      BIGINT NOT NULL REFERENCES document_types(id),
  file_name    TEXT NOT NULL,               -- the name the student gave it (shown, never used as a path)
  stored_name  TEXT NOT NULL UNIQUE,        -- random
  content_type TEXT NOT NULL,               -- detected
  size_bytes   BIGINT NOT NULL,
  sha256       TEXT NOT NULL,
  uploaded_by_staff BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,  -- NULL = the student
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX person_documents_person_idx ON person_documents (person_key, type_id);

CREATE TABLE application_documents (        -- status per application and document type
  application_id BIGINT NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
  type_id        BIGINT NOT NULL REFERENCES document_types(id),
  status         TEXT NOT NULL DEFAULT 'missing'
                 CHECK (status IN ('missing','uploaded','approved','rejected','not_needed')),
  reason         TEXT NOT NULL DEFAULT '',  -- why rejected / not needed (shown to the student when rejected)
  reviewed_by    BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  reviewed_at    TIMESTAMPTZ,
  reminded_at    TIMESTAMPTZ,
  PRIMARY KEY (application_id, type_id)
);

-- application_events gets the document changes (same table, field "document: Passport").
-- document_access_log: who opened which file, when (kept 1 year).

-- Permissions: documents.view, documents.manage → Manager, Counsellor; documents.override → Manager.
```

**Seeded document types** (names only, no facts): Passport, Academic certificates and transcripts, English test result, Offer letter, CAS / CoE, Bank statement or loan letter, Sponsor documents, TB test certificate, Tuition deposit receipt, Statement of purpose, CV, Recommendation letters, Health insurance (OSHC), Other.

**Seeded checklists:** UK Student visa and Australia Student visa, taken from `lib/checklists.ts`, with their source links. They start **switched off**: staff review them and switch them on.

## 5. Backend

- **Store** (`store/documents.go`):
  - types and checklists CRUD;
  - `ApplicationDocuments(appID)`, which joins the checklist for the application's country with the statuses and the person's files;
  - `AddPersonDocument`, `DeletePersonDocument`;
  - `SetDocumentStatus`, which logs to `application_events`;
  - `MissingForStage(appID, stage)`;
  - `DocumentStats`, for the board and dashboard.
- **Stage gate:** `UpdateApplication` calls `MissingForStage` in the same transaction. If anything is missing it returns `ErrDocumentsMissing{list}`, and the API answers 409 with the list. `{"override": true, "overrideReason": "…"}` works only with `documents.override`.
- **Uploads:**
  - `POST /api/student/documents` and `POST /api/admin/applications/{id}/documents`, as multipart, with `http.MaxBytesReader`.
  - Type sniffing, writing to a temporary file and then renaming it, and a per-person quota.
  - Uploading sets matching `application_documents` rows from missing or rejected to **uploaded**.
- **Downloads:** `GET /api/admin/documents/{id}` (documents.view) and `GET /api/student/documents/{id}` (owner only). Both are attachments, `no-store`, and logged.
- **Reminders** (`purgeVisits`-style daily job; email only when SMTP is set):
  - Students get one email at most every 3 days per application, listing missing or rejected documents for the current stage.
  - Counsellors get a daily list of documents waiting for review on applications they own.
- **Backups:** `backup.sh` also archives `DOCS_DIR`. Restore steps go in the script's header. These archives must go to S3 with encryption once S3 is set up.

## 6. Admin screens

1. **Application page → Documents panel**, grouped by stage:
   - each type with its status badge, files (with download), and Approve, Needs new copy (asks for a reason) and Not needed actions;
   - an upload button for staff;
   - a "3 of 7 approved" summary at the top.
2. **Stage change refused:** a dialog lists what's missing. Managers see "Move anyway", which asks for a reason.
3. **Applications board:** a small "docs 3/7" chip and a filter for "Waiting on documents" or "Documents to review".
4. **Dashboard:** a "Documents to review" card.
5. **Document types** (`/admin/document-types`) and **Document checklists** (`/admin/document-checklists`): edit types; for each country, pick types for each stage, required or optional, with the source and checked date.
6. **Enquiry page:** the person's files, across applications, for staff with `documents.view`.

## 7. What the student sees

- **Portal → "My documents"** (`/account/documents`):
  - for each application, what's needed now and later;
  - an upload button per document (camera or files on a phone);
  - each status in plain words: "We're checking it", "Approved", "Please send a new copy: <reason>".
- **Portal home:** "2 documents needed" when something is missing or was sent back.
- The public `/tools/document-checklist` stays as it is, for people without an account.

## 8. Security and privacy checklist

- The documents folder is outside the web root, readable only by `kansas-api`, and never served by nginx.
- Download URLs need a session and are never cached. Cloudflare must not cache `/api/*`, which is already the case.
- File names are never used as paths. The stored name is random.
- Formats are checked from the file's first bytes. Downloads are attachments with `nosniff`.
- Every file opening is logged. Access depends on the role's permissions.
- Uploads are rate-limited (student: 30 per hour).
- Deleting a person removes their files from disk. Backups age out under the existing retention.

## 9. Tests

- **Go:**
  - The gate refuses the stage change with a list of what's missing; an override needs the permission and a reason.
  - A student can't read or delete another person's file.
  - Format sniffing rejects an HTML file renamed to `.pdf`.
  - The size limit and the per-person quota are enforced.
  - Uploading sets the status to uploaded, and rejecting sends the reason to the student.
  - Delete person removes the files.
  - A Receptionist gets 403.
- **e2e:**
  - The student uploads a passport and a bank statement on mobile.
  - The counsellor approves one and asks for a new copy of the other.
  - The student sees the reason and uploads again.
  - The stage gate blocks, then allows, the stage change; the Manager override works.
  - The board chip and the dashboard card update.
- **Migration:** apply to a copy of the production database.

## 10. Rollout

1. Build on the `application-documents` branch, test, and send screenshots.
2. After "go live": back up, merge, and deploy. Create `DOCS_DIR` with the right owner and update `backup.sh`.
3. Staff review the UK and AU checklists and switch them on. **The gate only applies to applications whose country has an active checklist**, so nothing is blocked before that.
4. Email reminders start once SMTP is set up.

## 11. Questions for you (suggested defaults in bold)

1. Should missing documents **block** a stage change, or only warn? **Block, with a Manager override that needs a reason.**
2. Who can open student files? **Manager and Counsellor.** Receptionists can't.
3. Limits: **15 MB a file, 300 MB per student**; **PDF, JPG, PNG, HEIC**.
4. Can students delete files they uploaded? **Yes, until a file is approved.**
5. Should document backups wait for S3? **Keep them on the server, in the existing backup folder, until S3 is set up**, but note that the backups will then hold passports. S3 with encryption is the better home.
