# Automations: "when this happens, do that"

Feature 7 of the Agentcis gap list. Staff repeat the same steps by hand: give a new enquiry to a
counsellor, set a call-back task, send the welcome SMS, send the pre-departure checklist when a visa is
granted. An automation is a rule a Manager sets once and the system then follows for every record.

## Staff

- **Automations** in the menu (Managers). Each rule reads as a sentence:
  *When a new enquiry comes in from the Lead form about Australia: give it to Sita or Ram in turn,
  send the SMS "Welcome", and add a call task for its owner due tomorrow.*
- A rule has:
  - a name;
  - **one trigger**:
    - **A new enquiry comes in**, optionally only from some sources (contact form, visa enquiry,
      free visa check, popup, lead form, walk-in), one lead form, and some countries;
    - **An application reaches a stage** (one or more stages, e.g. Visa granted), optionally only
      for some countries. Recording a visa decision moves the stage, so "Visa granted" and "Visa
      refused" are covered;
  - **up to 5 steps**, done in order:
    - **Give it to staff**: one person, or several in turn. Only when nobody owns it yet. For an
      enquiry this sets the owner of the interest it created (or the person's other open
      interests without an owner); for an application, the application's owner;
    - **Add a task**: title (placeholders allowed, e.g. "Call {{first_name}}"), type, priority,
      due in 0–60 days, for the owner or a chosen staff member;
    - **Send a template** (email or SMS) to the student. It appears in the student's message log as
      sent by the automation; replies go to the owner if there is one, else the office.
- Rules start **off**. Switching one on applies it only to what happens **from then on**: nothing is
  done for old enquiries or applications.
- Before switching on, the editor says how many times the rule **would have run in the last 30
  days**, so a mistake (e.g. every enquiry gets an SMS) is visible first.
- Each rule shows its runs: when, for whom (link to the record), and what each step did (done,
  skipped and why, or failed and why). The list shows runs in the last 30 days and the last run.
- Duplicate and delete. Deleting keeps the messages and tasks it already made.

## How it runs

- A background job checks every 20 seconds for enquiries and stage changes from the last 2 days
  that a rule matches and hasn't handled yet (it waits 5 seconds after a record is saved, so the
  interest made with an enquiry exists). It reads the saved records and history, so every way a
  record changes is covered (website, lead form, check-in, convert to application, the visa
  decision, the stage list), and anything missed while the server was restarting is picked up.
- **Each rule runs at most once per enquiry or application.** An application going back and forth
  between stages does not repeat it.
- Steps cannot trigger other rules (giving an owner or adding a task is not a trigger), so rules
  can't set each other off in a loop.
- A message step is skipped if the same template already went to the same address in the last 24
  hours (someone who fills in two forms gets one welcome). If email or SMS isn't set up yet, the
  message waits like any other and is sent within 7 days of set-up, or expires.
- A step that fails (e.g. no valid phone for an SMS) doesn't stop the next one.

## Permissions

| Permission | Default roles | Allows |
|---|---|---|
| automations.manage | Manager | Create, edit, switch on/off and delete rules, and see their runs |

## Data (migration 033)

- `automations`: name, trigger, conditions (JSON), steps (JSON), on/off, active since, whose turn
  is next, who made and changed it.
- `automation_runs`: rule, enquiry or application, status, step results (JSON), time. Unique per
  rule and record.
- `messages.automation_id`: which rule sent a message.

## Not included

- Waiting periods ("3 days after…") and time-based triggers ("enquiry still new after 2 days"):
  the dashboard and weekly summary already show stale enquiries; a later version can add delays.
- Conditions on custom form answers, and "if/else" branches.
- Rules triggered by tasks, invoices or documents.
