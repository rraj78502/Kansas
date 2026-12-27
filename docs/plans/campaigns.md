# Campaigns

Feature 5 of the Agentcis gap list: one email or SMS to a group of students, such as an intake
opening, an education fair or a deadline. It is built on #4 (sending, templates, placeholders).

## Making one (Managers: `campaigns.manage`)

1. **Name and type**: a staff-only name; email or SMS.
2. **Who gets it**:
   - **Students who enquired**: filter by enquiry status, where they came from, the country they
     asked about (on the enquiry or an interest), a service they are interested in (not dropped),
     and the date they enquired.
   - Each person is counted once (their latest matching enquiry).
   - **Newsletter subscribers** (email only).
   - A live count shows how many will get it, and why others won't: no usable address, on the
     do-not-contact list, or sharing an address. A few example names are shown.
   - The limit is 5,000 people a campaign.
3. **Message**:
   - start from a template, or write one, using the same placeholders as one-to-one messages;
   - a preview for the first person;
   - for SMS, the parts per message and the total.
4. **Send**:
   - "Send me a test" (email) goes to yourself;
   - "Send to N people…" asks for confirmation. If the audience changed meanwhile, it stops and
     shows the new number.

## Sending

- It goes out in the background: every 30 seconds, 15 emails (about 30 a minute) or 30 SMS.
- Each message is personalised; for email, Reply-To is the person who pressed Send.
- If email or SMS isn't set up yet, the campaign waits and starts by itself once it is.
- The campaign page shows progress, with sent, waiting, failed, skipped, cancelled and unsubscribed
  counts (each a filter on the list of people). It refreshes while sending.
- **Pause**, **Resume**, **Cancel** (the people not reached yet won't get it).
- The do-not-contact list is checked again just before each message: someone added during a
  campaign is skipped.
- If the server restarts in the middle of a send, that one message is marked failed and not
  retried, because it may already have gone.

## Unsubscribe and the do-not-contact list

- Every campaign email ends with a short note and a personal unsubscribe link, and carries a
  `List-Unsubscribe` header for mail apps.
  - The link opens `/unsubscribe/<token>`, which shows the masked address and asks to confirm, so
    mail scanners that open links don't unsubscribe people.
  - Confirming adds the address to the do-not-contact list and removes it from the newsletter.
- SMS has no link (Kansas can't receive replies). When someone asks to stop, staff add the number
  to the **do-not-contact list**. Anyone with `messages.send` can add to it; only Managers can
  remove someone.
- One-to-one messages from the record (#4) are not blocked by the list: they are about the
  student's own case.

## Data (migration 031)

`campaigns`, `campaign_recipients` (a snapshot of the audience when sent, with each person's
token and outcome) and `marketing_optouts`.

## Not included

- Scheduling for later, and A/B tests.
- Open and click tracking: it needs tracking pixels or rewritten links. It could be added later
  if wanted.
- Attachments, and HTML email designs.
