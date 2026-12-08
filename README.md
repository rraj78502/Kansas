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
cp .env.example .env      # set POSTGRES_PASSWORD and ADMIN_TOKEN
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

## API

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/enquiries` | Contact or visa enquiry: `name`, `email`, `phone`, optional `message`, `course`, `country`, `visaType`; `source` is `contact` or `visa` |
| `POST` | `/api/newsletter` | Newsletter sign-up: `email` |
| `GET` | `/api/admin/enquiries?limit=50` | Latest enquiries. Needs `Authorization: Bearer $ADMIN_TOKEN` |
| `GET` | `/api/admin/subscribers?limit=50` | Latest subscribers. Same token |
| `GET` | `/healthz` | Health check including the database |

Form endpoints are rate limited per visitor (10 per 10 minutes) and use a hidden honeypot field to drop simple spam bots. Set `TRUST_PROXY=true` only when a reverse proxy that sets `X-Forwarded-For` (Caddy, nginx) is in front of the site. Docker Compose does this for you.

Example: view the latest enquiries

```bash
curl -H "Authorization: Bearer $ADMIN_TOKEN" https://kansas.edu.np/api/admin/enquiries
```

## Editing content

All business details live in `frontend/lib/site.ts`: contact info, social links, students, countries, courses, visa types and process steps. Styles are in `frontend/app/globals.css`.

## Tests

```bash
cd backend && go test ./...
cd frontend && npm run lint && npm run build
```
