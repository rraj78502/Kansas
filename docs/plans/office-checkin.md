# Office check-in (QR)

Feature 3 of the Agentcis gap list. Visitors to the Lokanthali office had no record unless someone
typed them in, and the front desk had no view of who was waiting or for how long.

## Visitors

- A poster at the entrance has a QR code. It opens `/check-in/<code>` on the visitor's phone; the
  office tablet can show the same page as a kiosk.
- The form has four things: name, phone, optional email, and why they're here (advice, documents,
  application update, visa, classes, payment, other), plus an optional note and a consent tick.
- They get a **queue number**. The page then shows "You're next", "N people ahead", and then
  "It's your turn: Ram is ready to see you". It refreshes by itself and survives a reload that day.
- A double tap or a second scan gives back the same number. The visitor's page never shows other
  visitors' names.
- The page is not indexed by search engines. It only works while check-in is on and the code
  matches; a Manager can replace the code, which retires old posters.

## Staff: Reception (`/admin/check-ins`)

- The live queue refreshes every 15 seconds, in three sections: Waiting, With staff and Finished
  today. Each visitor shows:
  - minutes waited (red after 20);
  - New or Returning, with their open applications, who usually sees them and their last visit;
  - their note, with a link to their enquiry.
- Actions:
  - **Call in** (the person clicking takes them);
  - **For…** (earmark for a colleague);
  - **Finish**, with an optional note of what happened;
  - **Left**, if they left without being seen;
  - **Undo**, on the same day.
- **Add walk-in** at the desk: for visitors without a phone; no consent tick is needed.
- Tiles show waiting now, with staff, average wait and visitors today (with how many are new).
  A date picker shows past days.
- Visits still open at the end of the day are closed by the 6-hourly job: waiting becomes left,
  with staff becomes done.

## Records

- A visitor is matched to their existing enquiries by email or phone (the same person key used
  everywhere). A first-time visitor becomes an enquiry with source **Walk-in (office)**, so the
  usual follow-up, interests and tasks apply.
- The enquiry page shows **Office visits** with the date, reason, who saw them and the notes.

## Permissions

| Permission | Default roles | Allows |
|---|---|---|
| checkins.manage | Manager, Counsellor, Receptionist | Queue, walk-ins, call in, finish |
| checkins.setup | Manager | Turn QR check-in on or off, welcome line, replace the code |

Anyone with checkins.manage can open and print the poster.

## Data (migration 029)

`office_visits` and `checkin_counters` (numbers restart at 1 each day). Enquiry source `walk-in`.
The setting `checkin` holds whether it is on, the code and the welcome line.

## Not included

- A TV "now serving" screen and SMS when it's your turn: SMS comes with #4 (Email/SMS).
- Several offices: one office for now; the code is a setting, so a second one can be added later.
