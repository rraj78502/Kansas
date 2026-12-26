# Email and SMS from the record, with templates

Feature 4 of the Agentcis gap list. Until now staff wrote to students from their own mailbox or phone,
so nobody else could see what had been said.

## Staff

- Each enquiry has an **Email and SMS** panel, with **Write email** and **Write SMS**.
  - Start from a template or a blank message.
  - Placeholders (student's first name, course, country, your name, office phone…) can be added with
    one click and are filled in when the message is sent.
  - A live preview shows exactly what the student receives, and who it goes to.
  - For an SMS, it shows the characters and the number of SMS parts. Nepali letters or special
    characters allow 70 characters a part instead of 160; this is shown so nobody pays for 3 parts
    by accident.
- The panel lists every message to the person (across all their enquiries): status, when, by whom,
  and which template. Click one to read it.
  - **Cancel** a message that's waiting; **Try again** on one that failed.
- **Messages** in the menu is the whole office's log, with search and filters by channel and status.
- **Templates** (Managers edit; everyone with the permission can see them): email or SMS, a name,
  subject for email, body; archive and restore. Three plain starter templates are included.

## Sending

- **Email** uses the server's SMTP settings (`SMTP_*`, already used for notifications). It is sent
  from the office address; **Reply-To is the staff member** who wrote it, so replies go to them.
- **SMS** uses Sparrow SMS (`SMS_TOKEN`, `SMS_FROM`; `SMS_URL` only for tests). Only Nepali mobile
  numbers (96/97/98 and 8 digits, with or without +977) are accepted.
- **Not set up yet:** the message is saved as "Waiting for set-up". When the server starts with
  email or SMS configured (and every 6 hours after that), waiting messages are sent, if they are
  less than 7 days old. Older ones are marked "Not sent (expired)" rather than surprising the
  student with old news.
- Each send is recorded with its outcome; a provider's error message is kept for staff (never the
  token).
- A staff member can send at most 100 messages an hour (a guard against mistakes or a misused
  session). Bulk sending belongs to #5 Campaigns.

## Permissions

| Permission | Default roles | Allows |
|---|---|---|
| messages.send | Manager, Counsellor, Receptionist | Write and send, see the log, cancel and retry |
| messages.templates | Manager | Create, edit and archive templates |

## Data (migration 030)

`message_templates` and `messages` (enquiry, person key, channel, address, subject, body, template,
status, error, SMS parts, sender, times).

## To switch on

- Email: set `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` in
  `/etc/kansas/api.env` and restart the API.
- SMS: open a Sparrow SMS account, get the token and an approved sender identity, set `SMS_TOKEN`
  and `SMS_FROM`, and restart. Other providers can be added behind the same interface.

## Not included

- Receiving replies inside the CRM (replies go to the staff member's inbox or phone).
- Attachments, rich-text email, scheduling a message for later.
- Bulk sending: that is #5 Campaigns, with unsubscribe handling.
