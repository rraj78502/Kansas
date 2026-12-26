# Plan: Pre-departure

Status: proposed, waiting for approval · Branch: `pre-departure` · Written 2026-12-26
Related: [Interested Services](interested-services.md) (applications and their stages) and [Quotations](quotations.md). Pre-departure picks up where an application reaches **Visa granted**.

## 1. Goal

Help every student who has a visa get ready to fly, and let staff see at a glance who is flying soon and what is still missing.

- **For the student:** a "Getting ready to fly" section in the portal.
  - Their own travel details.
  - A timeline counted back from their departure date.
  - Tick-off lists: documents to carry, money, health and insurance, packing.
  - A guide to arriving in their destination country.
- **For staff:** a **Departures** board.
  - It lists everyone flying in the next 60 days, with a readiness score and the items still missing.
  - It records the group pre-departure briefing and who attended.
- **For the website:** a public `/pre-departure` page that explains the service and brings in leads. All its wording is our own.

The Applyes page was the prompt for this. We do not copy its text, layout or images.

## 2. What exists today

| Piece | Today | Gap |
|---|---|---|
| `checklist_progress` (005) and `lib/checklists.ts` | UK and Australia visa document checklists; students' ticks are saved | Has only 2 "Before you fly" items; UK and Australia only; nothing about travel, money access, packing or arrival |
| `applications` (022) | Stages documents … visa_granted, enrolled | Nothing between the visa and enrolment; no departure date |
| `guides` (005) | Articles staff can edit, with `verified_on` | Free text: no fixed country sections, so no way to show "emergency numbers" for the student's country |
| Student portal | Profile, academics, checklist, study plans, quotes | No travel details |
| Push (Firebase) | Code exists; not set up on the server | Reminders wait for Firebase |

## 3. Key design decisions

1. **It starts from the application, not the student account.**
   - A departure belongs to one application, keyed by `application_id`.
   - It is created when the application reaches `visa_granted`. Staff can also open one early, for example for a student who got their visa elsewhere.
   - The student sees it when their portal email matches the application's person key, the same link "Your study plans" uses.
2. **The timeline is counted back from the flight date.**
   - Each task has a due offset, such as "56 days before departure" or "on arrival day + 7".
   - Until a flight date is entered, the timeline shows the order only.
3. **The task lists are managed in the admin, not written into the code.**
   - Each list has a **template** for each country, plus a general one that applies to every country.
   - Staff can add tasks for a country without a developer.
   - Item ids are stable, so students' ticks survive edits.
4. **Country arrival guides use fixed sections, and each is dated.**
   - The sections are: weather and clothing, getting around, emergency numbers, healthcare and insurance, student work rules, and banking and SIM.
   - Each section has `sources` and a `checked_on` date. A section that hasn't been checked in 12 months shows a "check with your counsellor" note.
   - **No facts are seeded.** Work-hour limits, emergency numbers and similar change, and wrong ones can hurt a student. Staff fill them in from official sources, as with university data (`verified_on`).
5. **Staff can tick for the student, and every tick records who made it.** For example, a counsellor ticks "Original documents in hand luggage" after the briefing.
6. **The readiness score is the share of required tasks done.** Overdue required tasks are shown in red on the Departures board.

## 4. Data model: migration `024_pre_departure.sql`

```sql
-- New stage between visa granted and enrolled
ALTER TABLE applications DROP CONSTRAINT applications_stage_check;
ALTER TABLE applications ADD CONSTRAINT applications_stage_check CHECK (stage IN
  ('documents','applied','offer','deposit','cas_coe','visa_lodged','visa_granted','ready_to_fly','departed',
   'visa_refused','enrolled','withdrawn'));

CREATE TABLE departures (
  id               BIGSERIAL PRIMARY KEY,
  application_id   BIGINT NOT NULL UNIQUE REFERENCES applications(id) ON DELETE CASCADE,
  person_key       TEXT NOT NULL,
  country          TEXT NOT NULL,          -- copied from the application, editable
  city             TEXT NOT NULL DEFAULT '',
  flight_date      DATE,                   -- local departure date from Nepal
  flight_details   TEXT NOT NULL DEFAULT '',   -- airline, flight number, transit
  arrival_date     DATE,
  accommodation    TEXT NOT NULL DEFAULT '',   -- address or hall name
  airport_pickup   TEXT NOT NULL DEFAULT '' CHECK (airport_pickup IN ('', 'university', 'arranged', 'self', 'not_needed')),
  enrolment_date   DATE,
  emergency_contact TEXT NOT NULL DEFAULT '', -- family contact in Nepal, staff-only
  briefing_id      BIGINT REFERENCES departure_briefings(id) ON DELETE SET NULL,
  briefing_attended BOOLEAN NOT NULL DEFAULT false,
  owner_id         BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  notes            TEXT NOT NULL DEFAULT '',   -- staff-only
  created_at, updated_at TIMESTAMPTZ ...
);

CREATE TABLE departure_tasks (           -- the template, managed in the admin
  id          BIGSERIAL PRIMARY KEY,
  key         TEXT NOT NULL UNIQUE,      -- stable id, e.g. 'hand-luggage-passport'
  country     TEXT NOT NULL DEFAULT '',  -- '' = every country
  section     TEXT NOT NULL CHECK (section IN ('documents','travel','money','health','packing','arrival')),
  label       TEXT NOT NULL,
  help        TEXT NOT NULL DEFAULT '',
  due_days    INT,                       -- days relative to flight_date (negative = before); NULL = no due date
  required    BOOLEAN NOT NULL DEFAULT true,
  active      BOOLEAN NOT NULL DEFAULT true,
  sort        INT NOT NULL DEFAULT 0
);

CREATE TABLE departure_progress (
  departure_id BIGINT NOT NULL REFERENCES departures(id) ON DELETE CASCADE,
  task_key     TEXT NOT NULL,
  done_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  by_staff     BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,   -- NULL = the student
  PRIMARY KEY (departure_id, task_key)
);

CREATE TABLE country_guides (
  country     TEXT NOT NULL,
  section     TEXT NOT NULL CHECK (section IN ('weather','transport','emergency','healthcare','work','money_sim')),
  body        TEXT NOT NULL DEFAULT '',  -- markdown, same renderer as guides
  sources     TEXT NOT NULL DEFAULT '',
  checked_on  DATE,
  updated_by  BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (country, section)
);

CREATE TABLE departure_briefings (       -- group sessions at the office or online
  id         BIGSERIAL PRIMARY KEY,
  title      TEXT NOT NULL,              -- "UK September intake briefing"
  starts_at  TIMESTAMPTZ NOT NULL,
  place      TEXT NOT NULL DEFAULT '',   -- office address or meeting link (staff share it)
  notes      TEXT NOT NULL DEFAULT '',
  created_by BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE departure_events (...);     -- same shape as application_events: flight date, owner, briefing, stage

-- Permission: departures.manage → Manager, Counsellor (Admin has '*')
```

`departure_briefings` is created before `departures` in the real migration.

**Seeded tasks (general, every country).** These hold practical steps only, with no country facts. They are our own wording:

| Section | Tasks (due relative to the flight) |
|---|---|
| documents | Passport valid for the whole course (−56) · Visa / BRP / grant letter checked for name and dates (−42) · Offer, CAS/CoE, and fee receipts printed and saved (−14) · Hand-luggage folder: passport, visa, offer, accommodation, insurance, money proof (−2) |
| travel | Flight booked and details given to Kansas (−42) · Baggage allowance checked (−14) · Arrival date fits the university's start (−42) · Airport pickup arranged or route planned (−14) |
| money | Tuition balance paid or plan agreed (−28) · Living money for the first month arranged (−14) · Card or account that works abroad, and family know how to send money (−14) · Some cash in local currency (−3) |
| health | Insurance or health cover confirmed (−28) · Medicines with prescriptions, enough for the first months (−14) · Copies of vaccination and medical records (−14) |
| packing | Clothes for the season you arrive in (−7) · Plug adaptor and phone charger in hand luggage (−3) · Checked against the airline's and country's banned items (−3) |
| arrival | Tell family you have arrived (0) · Get to your accommodation and check in (0) · Local SIM or eSIM (+3) · Enrol and attend orientation (+7) · Register with a doctor if your country needs it (+14) |

Country-specific tasks, such as UK eVisa / BRP steps or Australian OSHC, are **added by staff** in the admin from official guidance, with a source.

## 5. Backend

- **Store** (`store/departures.go`):
  - departures CRUD;
  - `DepartureFor(applicationID)`, created when needed when the stage becomes `visa_granted`;
  - tasks list and save;
  - progress tick and untick, recording `by_staff`;
  - country guide sections get and save;
  - briefings CRUD and attendance;
  - `ListDepartures` (flying within N days; filters for owner, country and briefing; readiness computed in SQL);
  - `DeparturesByPerson`.
- **Hook:** `UpdateApplication` creates the departure in the same transaction when the stage moves to `visa_granted` or later.
- **API**

| Route | Permission |
|---|---|
| `GET /api/admin/departures` (`?days=60&owner=&country=&briefing=`) · `GET /export` CSV | departures.manage |
| `GET/PATCH /api/admin/departures/{id}` · `POST /{id}/tasks/{key}` (tick/untick) · `GET /{id}/events` | departures.manage |
| `POST /api/admin/applications/{id}/departure` (open one early) | departures.manage |
| `GET/POST/PUT /api/admin/departure-tasks` | settings.manage (write) · departures.manage (read) |
| `GET/PUT /api/admin/country-guides/{country}` | content.manage (write) · departures.manage (read) |
| `GET/POST/PUT/DELETE /api/admin/briefings` · `PUT /briefings/{id}/attendance` | departures.manage |
| `GET /api/student/departure` · `PUT /api/student/departure` (travel details only) · `PUT /api/student/departure/tasks/{key}` | student session, matched by person key |
| `GET /api/content/country-guides/{country}` | public; used by the public page and the portal; only sections with text |

- **Students may edit** their flight, arrival, accommodation, pickup and enrolment date, and tick tasks. They never see staff notes, the emergency contact field, the owner or the history.

## 6. Admin screens

1. **Departures** (`/admin/departures`, in the nav under Applications):
   - Quick filters: Flying in 2 weeks · In 60 days · Not briefed · Low readiness (under 70% with under 14 days to go).
   - Each row shows the person, the country and city, the flight date with a countdown, a readiness bar, the next overdue task and the owner.
   - Export to CSV.
2. **Departure detail** (`/admin/departures/[id]`, also linked from the application page):
   - travel details;
   - the task list with who ticked each one and when;
   - briefing attendance;
   - notes and history.
3. **Briefings** (`/admin/briefings`): plan a session, invite the students flying in a date range (a list to copy for WhatsApp), and mark who attended.
4. **Pre-departure tasks** (`/admin/departure-tasks`): edit the general and per-country lists, with drag to reorder, due days and required or optional.
5. **Country guides** (`/admin/country-guides`): one page per country with the six fixed sections, each with sources and "checked on".
6. **Applications board:** new columns **Ready to fly** and **Departed**.

## 7. What the student sees

- **"Getting ready to fly" card** at the top of the portal home, from the moment of the visa grant:
  - a countdown ("Flying in 23 days");
  - their readiness;
  - the next three tasks.
- **Full page** `/account/departure`:
  1. **My travel details:** a form for flight, arrival, accommodation and pickup.
  2. **Timeline:** tasks grouped as *8+ weeks · 4–8 weeks · last 2 weeks · travel day · first 2 weeks*, each with a due date once the flight date is set.
  3. **Checklists by section** with ticks.
  4. **Your country guide:** the sections for their destination, each showing "checked on [date]".
  5. **Briefing:** the date and place of their session, if one is planned.
- **Print view:** a one-page "Travel day sheet" with their travel details, the hand-luggage list and emergency numbers from the guide. Useful at the airport without data.

## 8. Public page `/pre-departure`

- An original page:
  - what Kansas does after the visa;
  - the six areas (documents, travel, money, health, packing, arrival);
  - how the portal checklist works;
  - "Join our next briefing";
  - CTA: Free Visa Check or Book counselling.
- It shows the general packing tips. Country facts are shown only from guide sections that staff have checked.
- It is added to the sitemap and footer, with FAQ structured data.

## 9. Privacy and safety

- The emergency contact and notes are staff-only and are deleted with "Delete all their data".
- Flight details are visible only to the student and staff.
- Country guide facts are never seeded or generated. Each section shows its source and checked date. An unchecked section shows "Ask your counsellor".

## 10. Tests

- **Go:**
  - the departure is created when the stage moves to visa_granted, and not twice;
  - due dates come from the flight date;
  - readiness counts required tasks only;
  - students can't see staff fields or another person's departure;
  - task key renames are refused;
  - permissions: a Receptionist gets 403.
- **e2e:**
  - move an application to Visa granted;
  - the student fills in a flight date, ticks tasks and sees the countdown;
  - the Departures board shows the readiness and the overdue item;
  - mark a briefing as attended;
  - the travel day print view;
  - the public page on mobile.
- **Migration:** apply it to a copy of the production database. In particular, check that the stage constraint swap works with the existing applications.

## 11. Rollout

1. Build on the `pre-departure` branch, test, and send screenshots.
2. After "go live": back up, merge, and deploy under the memory cap.
3. Staff then fill in the country guides for the UK and Australia first, add country-specific tasks, and plan the first briefing.
4. Later, once Firebase is set up: reminder pushes 56, 14 and 2 days before the flight, and on the morning a task is due.

## 12. Questions for you (suggested defaults in bold)

1. Who manages departures? **Manager and Counsellor**. Receptionists can only see the board.
2. Should students be able to enter their own flight details? **Yes**. Staff can correct them.
3. Countries to fill in first: **UK and Australia**, then USA, Canada and New Zealand.
4. Is the pre-departure briefing a group session at the office? **Yes, group sessions, with attendance recorded**. One-to-one sessions can be a note on the departure.
5. Add "Departed" as a stage, set by hand when the student confirms they have arrived? **Yes**.
