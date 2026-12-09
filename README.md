# Kansas

Website for **Kansas National and International Study Consulting Service Pvt. Ltd.**, a study-abroad and visa consultancy in Lokanthali, Bhaktapur, Nepal ([kansas.edu.np](https://kansas.edu.np)).

| Part | Tech | Folder |
| --- | --- | --- |
| Website | Next.js 16 (App Router, TypeScript), static pages | `frontend/` |
| API | Go (standard library HTTP + pgx) | `backend/` |
| Database | PostgreSQL 17 | schema in `backend/internal/store/migrations/` |
| Reverse proxy | Caddy (automatic HTTPS) | `Caddyfile` |

Pages: Home, About Us, Abroad (countries), Visa and Contact Us. The contact form, the free visa enquiry form and the newsletter sign-up save to PostgreSQL through the Go API.

## Run everything with Docker

```bash
cp .env.example .env      # set POSTGRES_PASSWORD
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

Public form endpoints are rate limited per visitor (10 per 10 minutes) and use a hidden honeypot field to drop simple spam bots. Set `TRUST_PROXY=true` only when a reverse proxy that sets `X-Forwarded-For` (Caddy, Nginx) is in front of the site.

## Editing content

All business details live in `frontend/lib/site.ts`: contact info, social links, students, countries, courses, visa types and process steps.

Student photos are in `frontend/public/students/` (square JPEGs, 320px or larger). To replace one, overwrite the file with the same name. To add a student, add a line to `students` in `site.ts`; leave out `photo` and the card shows the student's initials instead. Styles are in `frontend/app/globals.css`.

## Tests

```bash
cd backend && go test ./...          # add TEST_DATABASE_URL=postgres://... (a throwaway database) to run the admin integration test
cd frontend && npm run lint && npm run build
```
