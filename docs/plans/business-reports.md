# Business reports and weekly summary

Feature 6 of the Agentcis gap list. Managers get one page that answers "how is the
business doing?" for any date range, and a short email every Sunday morning.

## What the reports page shows (`/admin/reports`)

A date range at the top (last 7 days, last 30 days, this month, last month, this
quarter, this year, or two custom dates, Nepal time, at most 366 days). Every
headline number is compared with the same length of time just before.

1. **Headlines**: new leads (people, not enquiries), applications started, visas
   granted, students departed, and, for people who can see invoices, money received.
2. **Leads**: per day (per week for long ranges), by source and by country asked about.
3. **Where good leads come from**: for each source, the people who enquired in the
   range and how many of those have since started an application and been granted a
   visa. This is a cohort: it follows those people forward to today.
4. **Funnel** for the same cohort: enquired, interest recorded, application started,
   offer, visa lodged, visa granted, departed. "Reached" means the application's
   history shows that stage or a later one; a refusal counts as having been lodged.
5. **Applications**: stage changes in the range (how many applications reached each
   stage), the open pipeline today by stage, and visa decisions in the range by
   country with the grant rate.
6. **Team**: one row per staff member with something to show: new interests they own,
   applications started that they own, stage moves they made, visas granted on their
   applications, tasks done, tasks overdue today, office visitors seen, and messages sent.
7. **Money** (only with the Invoices permission as well): invoiced, received and
   outstanding, by currency. Currencies are never added together.

Every table can be downloaded as CSV. Charts have a table view.

## Weekly summary email

- Sent on Sunday morning, the first working day of the week in Nepal (between 8:00 and
  14:00 Nepal time, by the existing 6-hour job, once a week), to every staff member whose
  role has the reports permission and who hasn't turned it off. Covers the last Sunday
  to Saturday against the week before.
- Contents: the headline numbers with change, top lead sources, visa decisions, and
  "needs attention": enquiries still marked new after 2 days, overdue tasks, and
  (for invoice users) overdue invoices. No student names: only counts, so the email is
  safe to read on a phone.
- Staff turn it on or off on My account. The reports page has "Preview" and "Email it
  to me now".
- If email isn't set up, nothing is sent and nothing is marked sent.

## Defaults I chose

- New permission `reports.view` ("Business reports", Overview group), given to Manager.
  Admin has every permission already.
- Leads are counted as people (person key), so a student who filled two forms is one lead.
- No new stored numbers: everything is worked out from existing records when asked,
  so reports are always current and nothing can drift.
- The week runs Sunday to Saturday, as the office week does in Nepal.
- No lead response-time report: enquiries don't keep a history of status changes, so
  it can't be measured honestly yet.
