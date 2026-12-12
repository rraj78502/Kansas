# Kansas

Website for **Kansas National and International Study Consulting Service Pvt. Ltd.**, a study-abroad and visa consultancy in Lokanthali, Bhaktapur, Nepal ([kansas.edu.np](https://kansas.edu.np)).

| Part | Tech | Folder |
| --- | --- | --- |
| Website | Next.js 16 (App Router, TypeScript), static pages | `frontend/` |
| API | Go (standard library HTTP + pgx) | `backend/` |
| Database | PostgreSQL 17 | schema in `backend/internal/store/migrations/` |
| Reverse proxy | Caddy for Docker (automatic HTTPS); Nginx on the live server | `Caddyfile`, `deploy/` |

Pages: Home, About Us, Abroad (countries), Visa, Contact Us and footer pages. The contact form, the free visa enquiry form and the newsletter sign-up save to PostgreSQL through the Go API. Company details, homepage and About text, student success stories and footer pages are edited in the admin panel.

## Run everything with Docker

```bash
cp .env.example .env      # set POSTGRES_PASSWORD and REVALIDATE_SECRET
docker compose up --build
```

Open http://localhost. In production, set `SITE_ADDRESS=kansas.edu.np, www.kansas.edu.np` in `.env` and Caddy will get HTTPS certificates automatically.

## Run locally without Docker

You need Node.js 22+, Go 1.22+ and PostgreSQL.

```bash
# 1. Database
createdb kansas

# 2. API (creates its tables on first start), http://localhost:8080
cd backend
DATABASE_URL="postgres://localhost:5432/kansas?sslmode=disable" go run ./cmd/server

# 3. Website, http://localhost:3000
cd frontend
npm install
npm run dev
```

The website proxies `/api/*` to the API (`BACKEND_URL`, default `http://localhost:8080`), so the browser only talks to one origin.

## Admin panel

Staff sign in at `/admin` to:

- see a dashboard of enquiries per day, by status, country and form
- search and filter enquiries, set their status (New, Contacted, In progress, Converted, Closed), keep internal notes, delete them and export to CSV
- view, remove and export newsletter subscribers
- add and remove admin users, and change their own password
- **Company settings**: company name, email, phone, address, map location, office hours, social and chat links, payment methods, homepage banner and numbers, About page text, and who gets enquiry emails
- **Students**: add, edit, reorder, hide or delete the "VISA Granted" stories, with a photo cropper (drag and zoom to frame the face)
- **Pages**: write the footer pages (FAQ, Careers, Scholarship, Terms…) with headings, lists and bold text; a page appears on the site once published

Saved changes show on the website within a few seconds: the API stores them in PostgreSQL and tells the website to refresh (`REVALIDATE_URL` + `REVALIDATE_SECRET`, which must match the website's `REVALIDATE_SECRET`). If the API is down, the website keeps serving the last content it had.

### Sign in with Google

Admins can sign in with Google instead of a password. NextAuth (in the website) handles the Google sign-in; the website then asks the API, server to server (`/api/internal/google-session`, protected by `INTERNAL_API_SECRET` and blocked at the proxy), to start a normal admin session. Only Google accounts whose verified email matches an admin user get in, and after the first sign-in the admin is tied to that Google account.

Setup (website environment): `AUTH_SECRET`, `AUTH_GOOGLE_ID`, `AUTH_GOOGLE_SECRET`, `AUTH_URL=https://kansas.edu.np/api/auth`, and the same `INTERNAL_API_SECRET` as the API. In Google Cloud Console, the OAuth client's authorised redirect URI must be `https://kansas.edu.np/api/auth/callback/google`. Google requires HTTPS on a real domain, so the button only appears when the panel is opened at the `AUTH_URL` address. To let someone sign in with Google, add their Google email under **Admin users**.

### Push notifications

Visitors can tap **Get notified on this device** in the footer (Firebase Cloud Messaging; needs HTTPS). Staff write and send notifications under **Website → Notifications**, see a preview, and get a delivery report; devices that unsubscribed are removed automatically.

- Website: `FIREBASE_API_KEY`, `FIREBASE_AUTH_DOMAIN`, `FIREBASE_PROJECT_ID`, `FIREBASE_STORAGE_BUCKET`, `FIREBASE_MESSAGING_SENDER_ID`, `FIREBASE_APP_ID` (Firebase console → Project settings → Your apps), optional `FIREBASE_VAPID_KEY`. The service worker is served from `/firebase-messaging-sw.js`.
- API (to send): `FCM_SERVICE_ACCOUNT_FILE`, the path to a service account key (Firebase console → Project settings → Service accounts → Generate new private key). Keep it readable only by the API user.

### Email alerts for new enquiries

Set `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD` and `SMTP_FROM` for the API, then add recipients under **Company settings → Email alerts** and use **Send a test email**. With Gmail: host `smtp.gmail.com`, port `587`, the Gmail address as username, and an [app password](https://myaccount.google.com/apppasswords) (needs 2-step verification). Replying to an alert answers the student directly.

### First admin

Create one from the server, typing the password on stdin:

```bash
cd backend
DATABASE_URL=... go run ./cmd/server create-admin -email you@example.com -name "Your Name"
# forgot a password?
DATABASE_URL=... go run ./cmd/server reset-password -email you@example.com
```

With Docker: `docker compose run --rm -T api create-admin -email you@example.com -name "Your Name" <<< 'a-long-password'`.

### Security

- Passwords are hashed with bcrypt; sessions are random tokens stored only as SHA-256 hashes, in an `HttpOnly`, `SameSite=Strict` cookie scoped to `/api/admin` (7-day expiry).
- State-changing admin requests must be JSON from the same origin (CSRF protection). Login is rate limited per IP.
- **Serve the site over HTTPS before using the admin panel in production**, then set `COOKIE_SECURE=true` (the default). `COOKIE_SECURE=false` is only for plain-HTTP testing.

## API

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/enquiries` | Contact or visa enquiry: `name`, `email`, `phone`, optional `message`, `course`, `country`, `visaType`; `source` is `contact` or `visa` |
| `POST` | `/api/newsletter` | Newsletter sign-up: `email` |
| `GET` | `/healthz` | Health check including the database |
| `POST` | `/api/admin/auth/login` · `logout` · `password` | Sign in / out, change password |
| `GET` | `/api/admin/auth/me` | Current admin |
| `GET` | `/api/admin/stats` | Dashboard numbers |
| `GET` | `/api/admin/enquiries?q=&status=&source=&page=&pageSize=` | Search and page through enquiries |
| `GET` `PATCH` `DELETE` | `/api/admin/enquiries/{id}` | View, update `status`/`notes`, delete |
| `GET` | `/api/admin/enquiries/export` · `/api/admin/subscribers/export` | CSV downloads |
| `GET` `DELETE` | `/api/admin/subscribers`, `/api/admin/subscribers/{id}` | Subscribers |
| `GET` `POST` `DELETE` | `/api/admin/users`, `/api/admin/users/{id}` | Admin users |
| `POST` | `/api/admin/users/{id}/password` | Set another admin's password (`password`); signs them out everywhere |
| `GET` | `/api/content` · `/api/pages/{slug}` · `/api/uploads/{name}` | Public website content, published pages, uploaded photos |
| `GET` `PUT` | `/api/admin/settings` | Company settings; `POST /api/admin/settings/test-email` sends a test |
| `GET` `POST` · `PUT` `DELETE` | `/api/admin/students`, `/api/admin/students/{id}` | Students; `POST /api/admin/students/reorder` with `ids` |
| `POST` | `/api/admin/uploads` | Upload a JPEG/PNG (multipart `file`, header `X-Requested-With: kansas-admin`) |
| `GET` · `GET` `PUT` | `/api/admin/pages`, `/api/admin/pages/{slug}` | Footer pages |
| `POST` | `/api/push/subscribe` · `/api/push/unsubscribe` | Browser push opt-in/out: `token` |
| `GET` · `POST` | `/api/admin/push`, `/api/admin/push/send` | Subscriber count and history; send `title`, `body`, optional `link` |
| `GET` | `/api/guides/{slug}` | A published guide with its sources |
| `POST` · `GET` | `/api/chat`, `/api/chat/{id}` | AI assistant: send `conversationId`, `message`; replies stream as server-sent events. Restore a conversation |
| `POST` | `/api/student/signup` · `verify` · `login` · `forgot` · `reset` | Email-and-password accounts: sign up (`name`, `email`, `phone`, `password`), confirm with the emailed `token`, sign in, request and use a reset link |
| `PUT` | `/api/student/phone` | Add or change the mobile number (`phone`); required before using the portal |
| `GET` `PUT` `DELETE` | `/api/student/me` | Student profile (signed-in students, cookie `kansas_student`); `POST /api/student/logout` |
| `GET` | `/api/student/enquiries` | Enquiries sent from the student's email (no staff notes) |
| `GET` `PUT` | `/api/student/checklist` | Document checklist ticks: `list`, `item` or `items`, `done` |
| `GET` `POST` | `/api/student/practice`, `/api/student/practice/options` | Practice history; start with `kind`, optional `category` |
| `GET` · `PUT` · `POST` | `/api/student/practice/{id}`, `.../answers`, `.../finish` | A session; save answers; submit for AI scoring |
| `GET` | `/api/student/progress` | Scores over time, overall and per topic |
| `GET` `PUT` | `/api/admin/tools` · `/api/admin/ai` | Funding calculator figures; AI limits and usage |
| `GET` `POST` · `PUT` `DELETE` | `/api/admin/questions`, `/api/admin/questions/{id}` | Interview question bank |
| `GET` · `GET` `DELETE` | `/api/admin/student-accounts`, `/api/admin/student-accounts/{id}` | Student accounts with practice, checklist and enquiries |
| `POST` | `/api/admin/student-accounts/{id}/password` | Set a student's password (`password`); confirms their email and signs them out everywhere |
| `GET` | `/api/admin/chats`, `/api/admin/chats/{id}` | AI assistant conversations |
| `GET` `POST` · `GET` `PUT` `DELETE` | `/api/admin/guides`, `/api/admin/guides/{slug}` | Guides |

Public form endpoints are rate limited per visitor (10 per 10 minutes) and use a hidden honeypot field to drop simple spam bots. Set `TRUST_PROXY=true` only when a reverse proxy that sets `X-Forwarded-For` (Caddy, Nginx) is in front of the site.

## Student portal and AI features

- **Free tools** (`/tools`): a funding calculator for UK and Australian student visas and a document checklist. Staff keep the figures, their sources and the "last checked" dates up to date under **AI & tool figures**. Australian figures show a warning until someone confirms them.
- **Guides** (`/guides`): each guide lists its official sources, when they were last checked and what changed. The admin list flags guides not checked for 90 days.
- **Student accounts** (`/account/signup`, `/account/login`): students sign up with Google (the same OAuth client as admins) or with email and password. Email accounts confirm their address with a link and can reset their password by email; this needs the SMTP settings, and the email form is hidden until they're set. Every student must give a valid mobile number (Nepali 98/97/96 numbers, or international with the country code); Google sign-ups are asked for it straight after signing up. Students get interview practice, progress, their checklist on any device and the status of enquiries sent from their email.
- **Interview practice**: pre-CAS, UKVI, Australia Genuine Student and US F-1 questions from the admin-managed question bank. Students answer out loud (browser speech recognition, best in Chrome or Edge) or type, and Claude scores each answer for content, communication and language.
- **AI assistant** (`/counsellor`): answers study-abroad questions using the company details and calculator figures; it points students to a counsellor for advice about their own case. Staff can read every conversation under **AI chats**.

The AI features need `ANTHROPIC_API_KEY` on the API server; without it they are hidden. Per-chat, per-visitor, per-student and site-wide daily limits are set in the admin panel.

## Editing content

Day-to-day content is edited in the admin panel (see above). Fixed structure lives in code: navigation, countries, courses, visa types and process steps in `frontend/lib/site.ts`; styles in `frontend/app/globals.css`. The original student photos are in `frontend/public/students/`; new ones uploaded in the admin panel are stored in `UPLOAD_DIR`.

## Live server (EC2)

Nginx on port 80 sends `/api/` to the Go API (`kansas-api`, port 8080) and everything else to Next.js (`kansas-web`, port 3000). Config files are in `deploy/`; secrets live in `/etc/kansas/api.env` and `/etc/kansas/web.env` (not in git). For local development the website reads `frontend/.env.local` (git-ignored; see `frontend/.env.example`).

**Deploy an update** (pulls, builds, restarts, checks; migrations run on API start):

```bash
~/Kansas/deploy/deploy.sh                      # main branch
BRANCH=some-branch ~/Kansas/deploy/deploy.sh
```

**Backups** run nightly at 02:00 Nepal time (`kansas-backup.timer`): a database dump and the uploaded photos go to `/var/backups/kansas`, kept for 14 days. Set `BACKUP_S3_URI` in `/etc/kansas/backup.env` to also copy them to S3. Backups on the same server don't survive losing the server, so an off-server copy is recommended.

```bash
sudo systemctl start kansas-backup        # back up now
sudo ls -l /var/backups/kansas            # list backups
# restore the database and photos
sudo systemctl stop kansas-api
sudo -u postgres pg_restore --clean --if-exists -d kansas < /var/backups/kansas/kansas-YYYYMMDD-HHMMSS.dump
sudo tar -xzf /var/backups/kansas/kansas-YYYYMMDD-HHMMSS-uploads.tar.gz -C /var/lib/kansas
sudo systemctl start kansas-api
```

Logs: `sudo journalctl -u kansas-api -u kansas-web -f`.

## Tests

```bash
cd backend && go test ./...          # add TEST_DATABASE_URL=postgres://... (a throwaway database) to run the admin integration test
cd frontend && npm run lint && npm run build
```

## SEO

- **Titles, descriptions, canonical URLs, Open Graph and Twitter Cards** come from `pageMeta()` in `frontend/lib/seo.ts`; every public page calls it. The sharing image is `frontend/public/og-image.png` (1200×630).
- **Structured data (JSON-LD):** Organization, LocalBusiness and WebSite on every page (from the company settings); BreadcrumbList on inner pages; FAQPage on `/visa` (questions in `visaFaqs`, `frontend/lib/site.ts`, shown on the page too); Article on guides; Review for each success story that has the student's own words (the "What the student said" box in Admin → Success stories).
- **Opening hours** for search engines are set in Admin → Settings → Company details. Phone and opening hours are left out of the markup until they're filled in.
- **sitemap.xml** gives each page's last-modified date: the later of when its code last changed in git (worked out at build time in `next.config.ts`) and when its admin-edited content changed.
- **robots.txt** lets every crawler in, except the admin panel, the API and students' signed-in pages.

## Lead capture and blog

- **Free visa check** (`/visa-check`): a four-step form (personal info, education, preferences, extra questions). Answers are saved as an enquiry with source `visa-check` and shown in Admin → Enquiries; an email goes to the addresses in Settings → Email alerts (default info.kansasconsulting@gmail.com) once SMTP is set up.
- **Popup**: after 30 seconds on a first visit, a corner card asks for email and mobile. It is not shown again for 7 days, or ever once someone has sent their details, and never on the contact, visa check, account or assistant pages. Leads arrive as source `popup`.
- **WhatsApp button**: set the number and pre-filled message in Settings → WhatsApp button. The number must be complete (977 + 10-digit mobile); the button is hidden while it is empty.
- **Blog** (`/blog`, `/blog/<slug>`): written in Admin → Blog with the same text format as pages (headings, lists, bold, links), a featured image, meta description and tags. Posts carry BlogPosting structured data and Facebook, WhatsApp and Viber share buttons. The three newest appear on the homepage.
- **Homepage numbers**: edit them in Settings → Homepage. They count up when scrolled into view.

## Visitor analytics

Admin → **Analytics** (`/admin/analytics`) shows visits, unique visitors, a visitor map, locations, top pages, devices, traffic sources and who is online now.

**How visits are collected.** The website shows a cookie banner. Only after a visitor clicks **Accept** does the page send `POST /api/track` with the page path, on each page change. Nothing is sent with **Decline**, or when the browser has Do Not Track or Global Privacy Control turned on. The API also ignores requests carrying `DNT: 1` or `Sec-GPC: 1`, as well as bots and headless browsers. The same visitor on the same page is logged at most once an hour. Admin pages and query strings are never logged.

**Location.**
- Behind Cloudflare, the API takes the visitor's address from `CF-Connecting-IP` and the country from `CF-IPCountry`. It only trusts these headers when the request really came from a Cloudflare address.
- If Cloudflare's *Add visitor location headers* managed transform is on (Rules → Transform Rules → Managed Transforms), the city and coordinates arrive with the request. The IP address is then never stored.
- Otherwise a background job looks the address up every 5 minutes, through ip-api.com's batch endpoint, in up to 3 batches of 100.
- Set `IPAPI_KEY` to use ip-api's paid HTTPS endpoint. Set `GEOIP_URL=off` to turn lookups off.
- ip-api's free endpoint is for non-commercial use only and works over plain HTTP.

**Privacy.**
- Raw IP addresses are kept only until the location lookup runs, and are deleted after 24 hours at most.
- Visitors are counted by a keyed hash of their address, using a random key held in the database.
- Logs older than 90 days are deleted automatically.
- "Online now" (visitors active in the last 5 minutes) is held in memory and resets when the API restarts.

| Endpoint (admin only) | Returns |
|---|---|
| `GET /api/admin/analytics/overview` | visits and unique visitors today, 7 and 30 days and all time; top page and referrer today; online now |
| `GET /api/admin/analytics/visitors?period=` | visitors by country and city |
| `GET /api/admin/analytics/map?period=` | map points with coordinates, recent pages and last visit |
| `GET /api/admin/analytics/pages?period=` | top 10 pages |
| `GET /api/admin/analytics/devices?period=` | mobile, desktop and tablet |
| `GET /api/admin/analytics/referrers?period=` | where visits started, by domain |
| `GET /api/admin/analytics/realtime` | online now, by page |

`period` is `today` (Nepal time), `week` (last 7 days), `month` (last 30 days) or `all`.

## Admin file store

Admin → Files keeps private files of any type and size on the server (`FILES_DIR`, e.g. `/var/lib/kansas/files`, which the `kansas-api` unit must list in `ReadWritePaths`). Only signed-in admins can list, download or delete them; downloads are always attachments, so an uploaded page or script never runs on the site.

Cloudflare's free plan refuses request bodies over 100 MB, so the browser sends files in 16 MB chunks (`POST /api/admin/files/uploads`, then `PUT /api/admin/files/uploads/{id}?offset=N`). An interrupted upload continues from the server's offset when the same file is chosen again; unfinished uploads untouched for 3 days are deleted. A new upload is refused if it would leave less than 5 GB free on the disk. nginx needs the `/api/admin/files/` block from `deploy/nginx-kansas.conf` (20 MB bodies, no buffering). These files are not in the nightly backup.

## UK course data (UCAS)

`ucas_courses` holds UK course listings, one row per course option (title, university, qualification, mode, start date, duration, campus, UCAS points, whether international applicants can apply, subjects), with the full original record in `data` and a full-text index on title, subjects and university. Load or replace it from a JSONL export:

```bash
deploy/import-ucas.sh /home/ec2-user/ucas_courses_2026_2027.jsonl
```

The swap happens in one transaction, so the site never sees a half-loaded table. Check UCAS's terms before showing this data on public pages.

Admin → **Course finder** searches it (admin-only: `GET /api/admin/courses`, `/courses/filters`, `/courses/{id}`).

Two smaller UCAS exports load the same way, each replacing its table in one transaction:

```bash
deploy/import-ucas-providers.sh    /home/ec2-user/ucas_providers.jsonl     # ucas_providers: website, UCAS code, UKPRN, region
deploy/import-ucas-scholarships.sh /home/ec2-user/ucas_scholarships.jsonl  # ucas_scholarships: awards by university, nationality and level
```

Admin → **Universities** shows each university's website, codes and UCAS-listed scholarships; course cards in the course finder list the scholarships open to international students at that course's level.

### University requirements for Nepali students

UCAS lists entry grades for UK qualifications only, so counsellors keep what each university asks of Nepali applicants in Admin → **Universities** (`university_requirements`, keyed by the UCAS provider id so it survives a reload of `ucas_courses`): partner flag, +2 and bachelor's minimums (percentage or GPA), foundation route, whether a 3-year bachelor's is accepted, IELTS overall and lowest band, English waiver and other tests, fees, deposit, intakes, deadlines, scholarships, the university's Nepal page and the date the details were checked.

- API (admin-only): `GET /api/admin/universities`, `GET|PUT|DELETE /api/admin/universities/{id}`. `PUT` replaces the whole record.
- The course finder shows these details on each course, filters to partners (`partner=1`) or universities with saved details (`saved=1`), and has a **Check a student** panel: it compares a student's +2 or bachelor's result and IELTS with each university's minimums and marks every course Meets, Below, Foundation route or Check. Percentages are compared only with percentages and GPAs only with GPAs; anything missing shows as Check. The student's results stay in the browser tab.

## Cloudflare-only origin

Nginx accepts requests only from Cloudflare's IP ranges (and localhost), so nobody can bypass Cloudflare's firewall by calling the server's IP directly. Anyone else gets 403.

- **Files:** `deploy/nginx-cloudflare-only.conf` is installed as `/etc/nginx/cloudflare-only.conf` and included by `kansas.conf`.
- **Refreshing the ranges:** Cloudflare rarely changes its ranges (published at https://www.cloudflare.com/ips/). If they change, regenerate the file, then copy it into place and run `sudo nginx -t && sudo systemctl reload nginx`.
- **Before moving DNS away from Cloudflare** (grey cloud) or adding another proxy in front, remove the `include` line, or the site will refuse every request.
