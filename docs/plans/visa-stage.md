# Plan: Visa stage

Status: proposed, waiting for approval · Branch: `visa-stage` · Written 2026-12-26
Related: [Application documents](application-documents.md) (documents and the stage gate), [Pre-departure](pre-departure.md) (opens at Visa granted), [Interested Services](interested-services.md) (applications and stages).

## 1. Goal

Cover the part of the journey between "CAS / CoE received" and "visa decided", which today is only two stage names (Visa lodged, Visa granted or refused).

- **Staff** record each visa appointment, any request for more information from the visa office, and the decision. They see what's due this week across all students.
- **Students** see their appointments, with what to bring; any request and its deadline; the money they must hold and the dates their bank statement must cover; and, at every moment, **one clear next step**.
- **Nothing is guessed.** Dates, places, amounts and decisions are entered by staff from official letters and pages. No page says or implies that a visa will be granted.

The Applyes "Visa Guidance" page was the prompt for this. We do not copy its text or design.

## 2. What exists today

| Piece | Today | Gap |
|---|---|---|
| Application stages | … cas_coe → visa_lodged → visa_granted / visa_refused | No appointments, no "more information requested", no record of the decision itself |
| My documents (025) | Checklist per country and stage, student uploads, review, stage gate | A visa office request can't add documents with a deadline |
| Funding calculator (`FundingCalculator.tsx`, `tools` in `lib/site.ts`) | Public UK/AU estimate in GBP/AUD and NPR | Not linked to a student; no statement dates; staff can't mark funds as checked |
| Interview practice (`/account/practice`) | AI-scored practice, off until the Anthropic key is added | No link from the visa stage |
| Pre-departure (024) | Opens at Visa granted | Doesn't know the visa's entry date or conditions |
| `/visa` page | Services, FAQs, enquiry form | No "prepare responsibly" or "common mistakes" sections |
| Email | Reminders written, waiting for SMTP | Nothing for appointments or deadlines |

## 3. Key design decisions

1. **One visa record per application**, created when the application reaches **CAS / CoE** (or by a "Start visa" button earlier). The same pattern as departures.
2. **Appointments are a list on that record.** Kinds:
   - biometrics;
   - medical / TB test;
   - document submission;
   - visa interview;
   - other.

   Each one has a date and time (Nepal time), a place, notes for the student, what to bring (prefilled per kind, editable), and a status: booked → attended / missed / rescheduled / cancelled.
3. **A request for information is its own item**: received on, deadline, what was asked (staff summary), and the document types it needs. Those documents are added to the application's documents with the request's deadline. The student sees them at the top of My documents. While a request is open, the application shows **"Information requested"**. This is a flag, not a new stage, so the stage gate and reports keep working.
4. **The decision is recorded on the visa record**, and recording it moves the stage:
   - **Granted:** decision date; visa start and end dates; entry date (or "enter by" date); conditions (work hours limit, study only at the sponsor, police registration if any) as staff text. This moves the stage to Visa granted, which opens pre-departure as today. The entry date is shown in pre-departure.
   - **Refused:** decision date, the reason stated in the letter (staff summary, **staff only by default**), and whether an appeal or review is possible with its deadline. This moves the stage to Visa refused and alerts the owner's Manager. The student sees a calm page: "Your counsellor will contact you to go through the letter and your options." No advice on appeals is generated.
   - **Withdrawn**: recorded the same way.
5. **Delayed** is not entered by hand. If an application has been in **Visa lodged** longer than the country's usual wait (a number staff set per country, empty by default), it is flagged to the counsellor on the board and in the morning digest. The student sees "Still waiting for the decision. This can take longer than usual; we'll tell you as soon as there's news."
6. **Funds check per application** (UK and Australia first):
   - Staff enter tuition fee, fee already paid, months, and London or not, the same inputs as the calculator. The amount is worked out with the **same code** as the public calculator. Shared logic moves to `lib/funding.ts`, so the two never disagree.
   - **Statement window**: from the planned lodge date, the 28 days the money must be held and the 31-day freshness limit (UK). For Australia, a note only, since there is no fixed window.
   - Staff mark "funds checked" after looking at the statement. This is not a document approval; the bank statement itself stays in My documents.
   - The rules (amounts, 28/31 days) stay in `lib/site.ts` with their official source links, as today. Nothing new is invented.
7. **Next step** is computed, never typed. Order:
   1. overdue request;
   2. documents to re-send;
   3. an appointment in the next 7 days;
   4. missing documents for the current stage;
   5. funds not checked (staff side);
   6. practice your visa interview (if the country has an interview and practice is on);
   7. "waiting for the visa office".

   One line on the portal home and the application page.

## 4. Data model: migration `026_visa_stage.sql`

```sql
visas (
  id, application_id UNIQUE → applications ON DELETE CASCADE, person_key,
  lodged_on DATE, reference TEXT,          -- reference: staff only
  planned_lodge_on DATE,
  funds JSONB NOT NULL DEFAULT '{}',        -- calculator inputs
  funds_checked_by → admin_users, funds_checked_at,
  decision TEXT '' | granted | refused | withdrawn, decided_on DATE,
  valid_from DATE, valid_to DATE, enter_by DATE, conditions TEXT,
  refusal_reason TEXT,                      -- staff only
  review_possible BOOLEAN, review_deadline DATE,
  notes TEXT,                               -- staff only
  owner_id, created_at, updated_at)

visa_appointments (
  id, visa_id → visas ON DELETE CASCADE, kind, starts_at TIMESTAMPTZ,
  place TEXT, bring TEXT, student_note TEXT,
  status booked | attended | missed | rescheduled | cancelled,
  reminded_at, created_by, created_at, updated_at)

visa_requests (
  id, visa_id → visas ON DELETE CASCADE, received_on DATE, due_on DATE,
  summary TEXT, student_text TEXT, status open | answered | closed,
  answered_on DATE, reminded_at, created_by, created_at, updated_at)
visa_request_documents (request_id, type_id)  -- links to document_types

visa_waits (country TEXT PRIMARY KEY, usual_days INT)  -- empty: no "delayed" flag
visa_events  -- history, same as departure_events
```

- **Permissions:** `visas.manage` for Manager and Counsellor. Receptionists see appointments for the day (`visas.view`) so they can greet students, but not refusal reasons or funds.
- **Backfill:** applications already at cas_coe or visa_lodged get an empty visa record.
- **Delete person** removes visa rows (cascade from applications) and the history entries.

## 5. Backend

- `store/visas.go`: get/create visa record, save details, appointments CRUD, requests CRUD (adding/removing request documents through the 025 functions), record decision (transaction: decision + stage move + history, reusing `UpdateApplication` so the stage gate and departure hook still run).
- `api/visas.go`:
  - admin: `GET/PUT /applications/{id}/visa`, `POST/PUT/DELETE /visa-appointments/{id}`, `POST/PUT /visa-requests/{id}`, `POST /applications/{id}/visa/decision`, `GET /visa/week` (appointments and deadlines for the next 7 days), `GET/PUT /visa-waits`;
  - student: `GET /api/student/visa` with appointments, open requests, decision (granted details only; refusal shows the calm message, not the staff reason), funds amount and statement dates, next step.
- **Reminders** (the same hourly job as documents, email only for now):
  - student: 3 days and 1 day before an appointment; requests 5 and 2 days before the deadline;
  - counsellor: the morning digest gains "appointments today" and "requests due this week"; missed appointments (still "booked" a day later) are flagged.
- **Refusal alert:** in-app notification and email (when SMTP is set) to Managers and the owner.
- The `.ics` calendar file for an appointment (student download) is a small, safe add: no external calendar service.

## 6. Admin screens

- **Application page → Visa panel** (below Documents, from CAS / CoE on):
  - lodged date and reference;
  - appointments list with an "Add appointment" form;
  - requests with deadline and linked documents;
  - funds box (inputs, amount, statement window, "Mark funds checked");
  - decision buttons (Granted / Refused / Withdrawn) that open a form.
- **Board:** chips for "appt Tue 10:00", "info due 3 Jan" (red when overdue), "waiting 40 days" (only when a usual wait is set).
- **Visa this week** page (`/admin/visa`): a calendar-like list of appointments and deadlines, filter by owner, printable for the front desk.
- **Settings → Visa waiting times:** usual days per country, empty by default.

## 7. What the student sees

- **Portal home:** the next-step card (one line, one button).
- **New portal page "Visa"** (shown once a visa record exists):
  - appointments with date, place, what to bring, and "Add to calendar";
  - open requests with the deadline and a button to My documents;
  - money to show, with the statement dates ("Your statement must show this amount every day from 2 Feb to 1 Mar, and be dated after 1 Mar");
  - interview practice link (if the country has an interview and practice is on);
  - after a decision: the visa details and "Next: pre-departure", or the calm refusal message.
- **My documents:** request documents at the top, with the deadline.
- Plain words and mobile first, as before. No promises about outcomes.

## 8. Public `/visa` page

Two new sections, written by us:

- **Prepare responsibly:** be truthful and consistent, follow the official guidance, start early, keep copies, no one can guarantee a visa.
- **Common mistakes:** starting late, missing documents, names or dates that don't match, unclear bank statements, missed appointments, memorised answers.

Each item links to the relevant tool (checklist, funding calculator, interview practice). No new facts or figures.

## 9. Security and privacy

- Refusal reasons, visa references and funds details are staff only (`visas.manage`). Receptionists get times and names only.
- Student API never returns another person's visa; ownership is checked by `person_key`, as in documents.
- Everything is logged in visa history; deleting a person removes it.
- `.ics` files are generated on request, never stored or sent to a third party.

## 10. Tests

- Go:
  - visa record created at cas_coe;
  - appointment CRUD and permission checks (Receptionist can see times, not reasons);
  - request adds documents with a deadline;
  - decision granted moves the stage and opens departure;
  - refused moves the stage, alerts, and hides the reason from the student;
  - delayed flag only when a usual wait is set;
  - funds amount matches the calculator for fixed inputs;
  - reminders sent once;
  - delete person.
- Frontend: tsc, next build on the e2e copy, and a Playwright walk-through:
  - staff add an appointment and a request;
  - the student sees both on a phone;
  - staff record a grant, then pre-departure shows the entry date.
- Migration on a copy of production.

## 11. Rollout

1. Build on `visa-stage`, tests and screenshots on the test copy.
2. Pull request; go live only with your go-ahead, after a fresh backup.
3. No server changes expected (no new folders or upload routes).
4. Staff then set usual waiting times per country if they want the "delayed" flag, and start entering appointments for current students.

## 12. Questions for you (suggested defaults in bold)

1. **Refusal reason visible to the student?** **No, staff only. The counsellor talks it through.** Alternative: show the summary after the counsellor marks it "discussed".
2. **Who records a decision?** **Manager and Counsellor; refusals alert Managers.** Alternative: only Managers.
3. **Receptionist access:** **today's appointment times and names only.** Alternative: none.
4. **Delayed flag:** **only for countries where staff set a usual wait (empty at start).** Alternative: a fixed 60 days for all.
5. **Funds check scope:** **UK and Australia (what the calculator covers); other countries get a notes box.** Alternative: notes box everywhere.
6. **Calendar file for appointments:** **yes (.ics download, nothing external).**
7. **Reminders:** **email when SMTP is set; WhatsApp or SMS later.**
