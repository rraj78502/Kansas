# Tasks

Feature 2 of the Agentcis gap list. Staff had follow-up dates on interests, but nowhere to keep
general to-dos, call-backs or reminders, or to hand work to a colleague.

## What staff get

- **Tasks page** (`/admin/tasks`):
  - a one-line quick add: what, who, when, with Today / Tomorrow / In a week shortcuts;
  - more options: type (to-do, call, email, meeting, document, payment), priority, time, repeat, details;
  - tabs: All open (grouped Overdue / Today / Coming up / No date), Overdue, Today, Next 7 days,
    Later, No date and Done, with counts;
  - a checkbox ticks a task off;
  - search covers tasks and student names;
  - "My tasks" / "Not assigned yet", plus for Managers "Everyone's" or one colleague;
  - a side panel shows the user's interest follow-ups that are due;
  - Managers also see a team table: open, late and done in the last 7 days, per person.
- **A task** opens in a window with:
  - editing (who, date, time, type, priority, repeat, details), Mark done, Cancel and Reopen;
  - comments;
  - history.
- **Repeating tasks** (daily, weekly or monthly): ticking one off creates the next, only once.
  If it was finished late, the next one moves to today or later. Monthly repeats on the 31st land
  on the last day of shorter months.
- **On every enquiry and application**: a Tasks panel lists the tasks about that student, from both
  the enquiry and their applications, with a quick add that links the new task to them.
- **Nav badge** on Tasks: overdue plus due today. The **dashboard** shows "Your tasks".
- **Email** (once SMTP is set up):
  - the assignee is emailed when someone else gives them a task;
  - every morning between 08:00 and 14:00 Nepal time, each person with overdue or today's tasks
    gets one list. The links open the task directly.

## Who sees what

| Permission | Default roles | Allows |
|---|---|---|
| tasks.use | Manager, Counsellor, Receptionist, Teacher, Editor | Their own tasks, ones they created, unassigned ones, and tasks about students whose records they can open |
| tasks.all | Manager | Everyone's tasks, the team table, removing anyone's comment |

Anyone can give a task to any colleague, for example Reception booking a call-back for a counsellor.

## Data (migration 028)

`tasks`, `task_comments` and `task_events`. A task can be about a person (through the enquiry's
person key) and/or an application. Once created, what a task is about cannot change.

## Not included

- Task templates or automatic tasks from stage changes: these belong to #7 Automations.
- Attachments on tasks: use the student's Documents.
