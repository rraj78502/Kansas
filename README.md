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
| `GET` | `/api/content` · `/api/pages/{slug}` · `/api/uploads/{name}` | Public website content, published pages, uploaded photos |
| `GET` `PUT` | `/api/admin/settings` | Company settings; `POST /api/admin/settings/test-email` sends a test |
| `GET` `POST` · `PUT` `DELETE` | `/api/admin/students`, `/api/admin/students/{id}` | Students; `POST /api/admin/students/reorder` with `ids` |
| `POST` | `/api/admin/uploads` | Upload a JPEG/PNG (multipart `file`, header `X-Requested-With: kansas-admin`) |
| `GET` · `GET` `PUT` | `/api/admin/pages`, `/api/admin/pages/{slug}` | Footer pages |
| `POST` | `/api/push/subscribe` · `/api/push/unsubscribe` | Browser push opt-in/out: `token` |
| `GET` · `POST` | `/api/admin/push`, `/api/admin/push/send` | Subscriber count and history; send `title`, `body`, optional `link` |

Public form endpoints are rate limited per visitor (10 per 10 minutes) and use a hidden honeypot field to drop simple spam bots. Set `TRUST_PROXY=true` only when a reverse proxy that sets `X-Forwarded-For` (Caddy, Nginx) is in front of the site.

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
