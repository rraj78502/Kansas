# Plan: Interested Services

Status: proposed, waiting for approval · Branch: `interested-services` · Written 2026-12-23
Related: [Lead Forms plan](lead-forms.md). Build Lead Forms first; this plan reuses its form field presets and adds a **Service** preset (a choice of the public services) to them.

## 1. Goal

Record **what each lead actually wants**, as one or more structured "interests", so counsellors know exactly what to talk about, nothing gets forgotten, and interests can be turned into real applications.

An example interest:

> **Student Visa · Australia · Master's · Information Technology · Feb 2027 intake** · budget NPR 25 lakh · priority High · next follow-up 5 Jan 2027

- **Understand the lead:** the enquiry page shows every interest the person has, across all their enquiries and their student account.
- **Convert:** one click turns an interest into an **Application**, with stages from documents through to visa granted.
- **Follow up:** each interest has a status, an owner and a next follow-up date. The dashboard lists the follow-ups that are due.
- **Plan for the future:** see how many leads want each intake, country or service, so you can plan seminars, university visits and staffing.

## 2. What exists today

| Piece | Today | Gap |
|---|---|---|
| `enquiries` | **One** country, course and visa type per enquiry; status `new / contacted / in_progress / converted / closed`; free-text notes; `details` JSONB | Only one interest, stored as free text; no intake, level or budget; status is for the whole lead, not each interest |
| Service list | `visaTypes` in `frontend/lib/site.ts` (Student, Business, Working, Job visa), hard-coded | Staff can't add services like IELTS classes, SOP help, admission only or a dependant visa |
| `student_accounts` | destination, study level, course, university, intake (filled in by the student) | Not linked to the enquiries in the admin; the portal only matches enquiries by email |
| `student_academics` | SEE, +2, Bachelor's, English tests, gaps | Already useful: shown next to the interests so counsellors can judge eligibility |
| `ucas_providers` / `ucas_courses` | UK universities and courses (admin only) | Can be used to pick a university for UK interests |
| Applications | **None** | New, kept small (section 4.3) |
| Staff assignment / follow-up dates | **None** | New, on each interest |

## 3. Key design decisions

1. **Interests belong to a person, not to one form submission.** One person often sends several enquiries: the pop-up, then contact, then a seminar form. A new **person key** groups them, using the normalised email or, when there is none, the normalised phone number. The enquiry page shows *all* interests for that person. No big "contacts" rebuild is needed in v1.
2. **A service list managed in the admin replaces the hard-coded visa types.** It is seeded with the current four visa types plus common services. The public site keeps showing only the services marked *public*.
3. **Interests are created automatically from what leads already tell us.** A contact or visa-check enquiry with country, course or visa type creates a draft interest. A Lead Form "service" field does the same.
4. **Applications are deliberately minimal in v1:** a stage, the university, the course, the intake, dates and notes. Full application management (documents, tasks, fees, partner universities) is a separate later plan.

## 4. Data model: migration `022_interested_services.sql`

(It becomes `021` if this is built before Lead Forms.)

### 4.1 Services (managed in the admin)
```sql
CREATE TABLE services (
  id          BIGSERIAL PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,          -- "Student Visa", "IELTS Classes", "SOP Writing"
  category    TEXT NOT NULL DEFAULT 'visa' CHECK (category IN ('visa','admission','test-prep','documentation','other')),
  description TEXT NOT NULL DEFAULT '',
  public      BOOLEAN NOT NULL DEFAULT true, -- offered on website forms
  active      BOOLEAN NOT NULL DEFAULT true,
  sort        INT NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

**Seeded services:**
- Student Visa
- Business Visa
- Working Visa
- Job Visa
- Visitor Visa
- Dependant / Spouse Visa
- University Admission only
- IELTS / PTE Classes
- SOP & Documentation
- Visa Refusal Review

### 4.2 Interests
```sql
CREATE TABLE lead_interests (
  id              BIGSERIAL PRIMARY KEY,
  person_key      TEXT NOT NULL,                  -- 'e:<email>' or 'p:<digits>'
  enquiry_id      BIGINT REFERENCES enquiries(id) ON DELETE SET NULL,   -- where it came from
  student_id      BIGINT REFERENCES student_accounts(id) ON DELETE SET NULL,
  service_id      BIGINT NOT NULL REFERENCES services(id) ON DELETE RESTRICT,
  country         TEXT NOT NULL DEFAULT '',       -- gb | us | au | ca | in | other
  study_level     TEXT NOT NULL DEFAULT '',       -- bachelor | master | diploma | phd | foundation
  course          TEXT NOT NULL DEFAULT '',
  university      TEXT NOT NULL DEFAULT '',
  provider_id     BIGINT REFERENCES ucas_providers(id) ON DELETE SET NULL,  -- optional, UK
  intake          DATE,                           -- first day of the intake month
  budget_npr      BIGINT,                         -- optional, in rupees
  priority        TEXT NOT NULL DEFAULT 'normal' CHECK (priority IN ('low','normal','high')),
  status          TEXT NOT NULL DEFAULT 'interested'
                  CHECK (status IN ('interested','discussed','quoted','converted','on_hold','dropped')),
  drop_reason     TEXT NOT NULL DEFAULT '',       -- chosen when dropped: budget, chose another agent, refused, not eligible, no response…
  owner_id        BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,     -- responsible counsellor
  next_follow_up  DATE,
  notes           TEXT NOT NULL DEFAULT '',
  auto_created    BOOLEAN NOT NULL DEFAULT false, -- made from a form, not yet checked by staff
  created_by      BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX lead_interests_person_idx   ON lead_interests (person_key);
CREATE INDEX lead_interests_followup_idx ON lead_interests (next_follow_up) WHERE status IN ('interested','discussed','quoted','on_hold');
CREATE INDEX lead_interests_intake_idx   ON lead_interests (intake);

ALTER TABLE enquiries ADD COLUMN person_key TEXT NOT NULL DEFAULT '';
CREATE INDEX enquiries_person_idx ON enquiries (person_key);
-- The migration fills person_key for existing enquiries (lower(trim(email)), else the phone digits).
```

**History:** every change of status, owner or follow-up date is written to `lead_interest_events (interest_id, at, by, field, old, new)`, so you can see who did what and when.

### 4.3 Applications (minimal)
```sql
CREATE TABLE applications (
  id           BIGSERIAL PRIMARY KEY,
  interest_id  BIGINT UNIQUE REFERENCES lead_interests(id) ON DELETE SET NULL,
  person_key   TEXT NOT NULL,
  service_id   BIGINT NOT NULL REFERENCES services(id),
  country      TEXT NOT NULL DEFAULT '',
  university   TEXT NOT NULL DEFAULT '',
  course       TEXT NOT NULL DEFAULT '',
  intake       DATE,
  stage        TEXT NOT NULL DEFAULT 'documents'
               CHECK (stage IN ('documents','applied','offer','deposit','cas_coe','visa_lodged','visa_granted','visa_refused','enrolled','withdrawn')),
  owner_id     BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  notes        TEXT NOT NULL DEFAULT '',
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
```
Stage changes are logged to `application_events` in the same way. When an interest is converted, the interest is set to `converted` and the enquiry to `converted`.

## 5. How interests get created

| Trigger | Result |
|---|---|
| Contact form with country, course or visa type | A draft interest (`auto_created = true`) with that service, country and course |
| Free Visa Check | A draft interest: Student Visa, plus the country, level and intake from the answers |
| Lead Form with a *Service* / *Country* / *Level* / *Intake* field | A draft interest from those answers |
| Pop-up | No interest (name and phone only) |
| Counsellor during a call | **+ Add interest** on the enquiry page |
| Student updates their portal profile (destination, level, course, intake) | Fills in a matching draft interest for that person, or creates one if there is none. It never overwrites values a counsellor has set |

**Drafts:**
- Draft interests show a "Check" badge until a counsellor confirms or edits them.
- A duplicate draft is not created when the person already has an open interest for the same service and country.

## 6. Backend (Go)

**Store** (`internal/store/interests.go`, `services.go`, `applications.go`)
- Services: list, save, archive.
- Interests:
  - `InterestsByPerson`, `CreateInterest`, `UpdateInterest`, `ConvertInterest` (transaction: create the application and set both statuses);
  - `FollowUpsDue(ownerID, until)`;
  - `InterestStats` (by service, country, intake month, status and drop reason).
- Applications: list (filters: stage, owner, country, intake), get, update stage (logged).
- `personKey(email, phone)` helper, used whenever an enquiry or student account is created.

**Admin API**

| Route | Permission |
|---|---|
| `GET/POST /api/admin/services`, `PUT /api/admin/services/{id}` | `settings.manage` |
| `GET /api/admin/people/{key}/interests` | `enquiries.manage` |
| `POST /api/admin/interests`, `PATCH /api/admin/interests/{id}` | `enquiries.manage` |
| `POST /api/admin/interests/{id}/convert` | `enquiries.manage` |
| `GET /api/admin/interests?status=&service=&country=&intake=&owner=&due=` | `enquiries.manage` |
| `GET /api/admin/follow-ups` (mine / everyone) | `enquiries.manage` |
| `GET /api/admin/applications`, `GET/PATCH /api/admin/applications/{id}` | new `applications.manage` |
| `GET /api/admin/interests/stats` | `dashboard.view` |

**New permission `applications.manage`:**
- given by default to Admin (`*`), Manager and Counsellor;
- not given to Receptionist, who can record interests but not manage applications.

**Public:** `GET /api/content` also returns the public services list. The website forms use it instead of the hard-coded `visaTypes`. `lib/site.ts` keeps the descriptions for the Visa page.

**Student portal:** `GET /api/student/plans` lets a signed-in student see their interests and applications as read-only. Statuses are shown in plain words ("Applied", "Offer received"); internal notes, priority, budget and drop reasons are never sent.

## 7. Admin UI

- **Enquiry detail page:** a new **"What they want"** panel at the top:
  - one card per interest: service · country · level · course · intake · status · owner · follow-up;
  - **+ Add interest**, inline edit, change status, **Convert to application**;
  - a "Check" badge on drafts from forms;
  - beside it: the person's other enquiries, their student-account profile and academic summary, if they have them.
- **Interests list** (`/admin/interests`), in the Enquiries nav group:
  - a table with filters: service, country, level, intake, status, owner, follow-up due;
  - bulk actions: assign owner, set follow-up;
  - CSV export.
- **Follow-ups:**
  - a dashboard card "My follow-ups today / overdue" for each counsellor;
  - a full list at `/admin/interests?due=today`;
  - an optional push notification at 9:00 NPT with the count due, when push is configured.
- **Applications** (`/admin/applications`):
  - a list plus a simple board view by stage (one column per stage, cards move with a stage menu, no drag library);
  - a detail page with stage history and notes.
- **Services** (`/admin/settings/services`): add, rename, reorder, mark public or hidden, archive.
- **Dashboard and "Plan ahead" report:**
  - interest counts by intake month (next 12 months) and country;
  - conversion rate by service (interested → converted);
  - top drop reasons;
  - a pipeline count per status.

  This answers questions like "How many people want Australia Feb 2027?" and "Why do we lose leads?"
- **RBAC:** the nav and pages are hidden by permission, as with the existing role system.

## 8. Privacy and data rules
- Budget, priority, drop reason and notes are **staff-only**. They never appear in the student portal or any public API.
- `person_key` is used only inside the system to group records. It is never shown publicly or put in URLs; the admin URL uses the enquiry id.
- Deleting an enquiry keeps its interests (they belong to the person). A new **"Delete person"** action deletes all their enquiries, interests and applications together, for "please delete my data" requests. Only `staff.manage` can use it.
- A student can't change an interest from the portal (read-only), apart from their own profile fields, which already exist.

## 9. Testing
- **Go store tests:**
  - `personKey` normalisation (email case and spaces, Nepali phone formats `98…`, `+977 98…`, `977-98…`);
  - creating draft interests from each trigger, and not duplicating them;
  - the convert transaction;
  - follow-ups due;
  - stats.
- **Go API tests:**
  - RBAC: Teacher and Editor get 403; Receptionist can edit interests but not applications;
  - the student portal never returns staff-only fields;
  - converting the same interest twice returns 409;
  - event logs are written.
- **Migration test:** `person_key` is filled correctly for existing enquiries.
- **Playwright on the e2e stack only** (never production):
  1. Submit a visa check and see the draft interest.
  2. Confirm it, assign an owner and set a follow-up.
  3. See it on the dashboard.
  4. Convert it and move the application through its stages.
  5. Check that the student sees "Applied" in the portal.
- **Screenshots** on desktop and mobile before go-live.

## 10. Delivery phases

| # | Phase | Contents | Estimate |
|---|---|---|---|
| 1 | Data | migration, `personKey`, filling it for existing enquiries, store and tests | 0.5 day |
| 2 | Services | admin services page; website forms read services from the API | 0.25 day |
| 3 | Interests | auto-drafts from forms, API, "What they want" panel, interests list, bulk actions | 0.75 day |
| 4 | Follow-ups | owner, due dates, dashboard card, optional morning push | 0.25 day |
| 5 | Applications | convert, list and board, stage history, `applications.manage` | 0.5 day |
| 6 | Reports and portal | Plan-ahead report, conversion and drop reasons, student "My plans" | 0.4 day |
| 7 | Checks and release | Playwright, screenshots, your review, backup, deploy | 0.15 day |

**Total: about 2.8 working days.** All work happens on the `interested-services` branch and is tested on the e2e stack. The live site changes only after your go-ahead. The migration only adds tables and columns; existing enquiries are untouched except for the new `person_key`.

## 11. Not in v1 (possible later)
- Full **Application Management**: document collection per application, university portal logins, offer letters, fee and commission tracking, partner and agent management.
- **Quotations** (Agentcis "Quotations"): a price quote per interest, which needs fee data per service.
- **Office Check-In** (Agentcis): a walk-in queue on a reception tablet. It could build on the Walk-in lead form.
- Automatic emails or SMS at each stage, which need SMTP or an SMS provider first.
- A full contacts/CRM rebuild that merges people across email and phone changes.

## 12. Decisions needed from you
1. **Applications in v1:** include the minimal Applications module, or record interests only for now? (Plan: include it; it's what makes "convert" useful.)
2. **Services list:** is the seeded list right? What else do you sell (e.g. air tickets, accommodation, insurance, loans)?
3. **Budget field:** useful, or leave it out?
4. **Owner rules:** should new leads be assigned automatically (round-robin among counsellors, or by country), or always by hand? (Plan: by hand in v1.)
5. **Morning follow-up push:** yes or no? It only works once Firebase push is set up.
6. **Order:** build Lead Forms first, then Interested Services (recommended), or this first?
