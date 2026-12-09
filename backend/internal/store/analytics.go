package store

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Visit is one logged page visit.
type Visit struct {
	IP           string // raw IP; stored only while the location is unknown
	IPHash       string
	Country      string // ISO 3166 alpha-2, e.g. "NP"
	City         string
	Lat, Lng     *float64
	PageURL      string
	Referrer     string
	ReferrerHost string
	Entry        bool // first page of the visit
	UserAgent    string
	DeviceType   string
}

// GeoResult is a looked-up location for a raw IP. OK false means the lookup
// failed for good (e.g. a reserved address): the IP is dropped all the same.
type GeoResult struct {
	IP       string
	OK       bool
	Country  string
	City     string
	Lat, Lng float64
}

// AnalyticsStore holds visitor analytics.
type AnalyticsStore interface {
	AnalyticsKey(ctx context.Context) ([]byte, error)
	LogVisit(ctx context.Context, v Visit) (logged bool, err error)
	PendingGeoIPs(ctx context.Context, limit int) ([]string, error)
	SaveGeo(ctx context.Context, results []GeoResult) error
	PurgeVisits(ctx context.Context, before, rawIPBefore time.Time) (deleted int64, err error)

	AnalyticsOverview(ctx context.Context, today, week, month time.Time) (AnalyticsOverview, error)
	AnalyticsLocations(ctx context.Context, since time.Time) ([]LocationRow, error)
	AnalyticsMap(ctx context.Context, since time.Time) ([]MapPoint, error)
	AnalyticsPages(ctx context.Context, since time.Time, limit int) ([]PageRow, error)
	AnalyticsDevices(ctx context.Context, since time.Time) ([]PageRow, error)
	AnalyticsReferrers(ctx context.Context, since time.Time, limit int) ([]PageRow, error)
}

// Counts is visits (deduplicated page views) and distinct visitors.
type Counts struct {
	Visits   int `json:"visits"`
	Visitors int `json:"visitors"`
}

type AnalyticsOverview struct {
	Today      Counts  `json:"today"`
	Week       Counts  `json:"week"`
	Month      Counts  `json:"month"`
	All        Counts  `json:"all"`
	TopPage    PageRow `json:"topPage"`
	TopReferer PageRow `json:"topReferrer"`
}

type LocationRow struct {
	Country   string    `json:"country"`
	City      string    `json:"city"`
	Visitors  int       `json:"visitors"`
	Visits    int       `json:"visits"`
	LastVisit time.Time `json:"lastVisit"`
}

type MapPoint struct {
	LocationRow
	Lat   float64  `json:"lat"`
	Lng   float64  `json:"lng"`
	Pages []string `json:"pages"`
}

// PageRow is a labelled count: a page, a device type or a referrer domain.
type PageRow struct {
	Label    string `json:"label"`
	Visits   int    `json:"visits"`
	Visitors int    `json:"visitors"`
}

func (p *Postgres) AnalyticsKey(ctx context.Context) ([]byte, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if _, err := p.pool.Exec(ctx, `INSERT INTO analytics_key (id, key) VALUES (1, $1) ON CONFLICT (id) DO NOTHING`, key); err != nil {
		return nil, err
	}
	err := p.pool.QueryRow(ctx, `SELECT key FROM analytics_key WHERE id = 1`).Scan(&key)
	return key, err
}

// LogVisit stores v unless the same visitor saw the same page in the last hour.
// A location already known for this visitor is reused, so the raw IP is only
// kept when it still needs looking up.
func (p *Postgres) LogVisit(ctx context.Context, v Visit) (bool, error) {
	if v.Lat == nil {
		var country, city string
		var lat, lng *float64
		err := p.pool.QueryRow(ctx, `SELECT country, city, lat, lng FROM visitor_logs
			WHERE ip_hash = $1 AND ip IS NULL AND lat IS NOT NULL ORDER BY id DESC LIMIT 1`, v.IPHash).Scan(&country, &city, &lat, &lng)
		switch {
		case err == nil:
			v.City, v.Lat, v.Lng = city, lat, lng
			if country != "" {
				v.Country = country
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return false, err
		}
	}
	ip := &v.IP
	if v.Lat != nil || v.IP == "" {
		ip = nil
	}
	tag, err := p.pool.Exec(ctx, `INSERT INTO visitor_logs
		(ip, ip_hash, country, city, lat, lng, page_url, referrer, referrer_host, entry, user_agent, device_type)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
		WHERE NOT EXISTS (SELECT 1 FROM visitor_logs WHERE ip_hash = $2 AND page_url = $7 AND created_at > now() - interval '1 hour')`,
		ip, v.IPHash, v.Country, v.City, v.Lat, v.Lng, v.PageURL, v.Referrer, v.ReferrerHost, v.Entry, v.UserAgent, v.DeviceType)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (p *Postgres) PendingGeoIPs(ctx context.Context, limit int) ([]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT ip FROM visitor_logs WHERE ip IS NOT NULL
		GROUP BY ip ORDER BY min(id) LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// SaveGeo fills in the locations and forgets the raw IPs.
func (p *Postgres) SaveGeo(ctx context.Context, results []GeoResult) error {
	batch := &pgx.Batch{}
	for _, g := range results {
		if g.OK {
			batch.Queue(`UPDATE visitor_logs SET ip = NULL, city = $2, lat = $3, lng = $4,
				country = CASE WHEN $5 <> '' THEN $5 ELSE country END WHERE ip = $1`, g.IP, g.City, g.Lat, g.Lng, g.Country)
		} else {
			batch.Queue(`UPDATE visitor_logs SET ip = NULL WHERE ip = $1`, g.IP)
		}
	}
	return p.pool.SendBatch(ctx, batch).Close()
}

func (p *Postgres) PurgeVisits(ctx context.Context, before, rawIPBefore time.Time) (int64, error) {
	if _, err := p.pool.Exec(ctx, `UPDATE visitor_logs SET ip = NULL WHERE ip IS NOT NULL AND created_at < $1`, rawIPBefore); err != nil {
		return 0, err
	}
	tag, err := p.pool.Exec(ctx, `DELETE FROM visitor_logs WHERE created_at < $1`, before)
	return tag.RowsAffected(), err
}

func (p *Postgres) AnalyticsOverview(ctx context.Context, today, week, month time.Time) (AnalyticsOverview, error) {
	var o AnalyticsOverview
	err := p.pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE created_at >= $1), count(DISTINCT ip_hash) FILTER (WHERE created_at >= $1),
		count(*) FILTER (WHERE created_at >= $2), count(DISTINCT ip_hash) FILTER (WHERE created_at >= $2),
		count(*) FILTER (WHERE created_at >= $3), count(DISTINCT ip_hash) FILTER (WHERE created_at >= $3),
		count(*), count(DISTINCT ip_hash)
		FROM visitor_logs`, today, week, month).Scan(
		&o.Today.Visits, &o.Today.Visitors, &o.Week.Visits, &o.Week.Visitors,
		&o.Month.Visits, &o.Month.Visitors, &o.All.Visits, &o.All.Visitors)
	if err != nil {
		return o, err
	}
	if pages, err := p.AnalyticsPages(ctx, today, 1); err != nil {
		return o, err
	} else if len(pages) > 0 {
		o.TopPage = pages[0]
	}
	refs, err := p.AnalyticsReferrers(ctx, today, 5)
	if err != nil {
		return o, err
	}
	for _, r := range refs { // the busiest real source, not "direct"
		if r.Label != "" {
			o.TopReferer = r
			break
		}
	}
	return o, nil
}

func (p *Postgres) AnalyticsLocations(ctx context.Context, since time.Time) ([]LocationRow, error) {
	rows, err := p.pool.Query(ctx, `SELECT country, city, count(DISTINCT ip_hash), count(*), max(created_at)
		FROM visitor_logs WHERE created_at >= $1 GROUP BY country, city
		ORDER BY 3 DESC, 5 DESC LIMIT 300`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (LocationRow, error) {
		var l LocationRow
		err := row.Scan(&l.Country, &l.City, &l.Visitors, &l.Visits, &l.LastVisit)
		return l, err
	})
}

func (p *Postgres) AnalyticsMap(ctx context.Context, since time.Time) ([]MapPoint, error) {
	rows, err := p.pool.Query(ctx, `SELECT country, city, count(DISTINCT ip_hash), count(*), max(created_at),
		round(avg(lat)::numeric, 3)::float8, round(avg(lng)::numeric, 3)::float8,
		(array_agg(page_url ORDER BY created_at DESC))[1:40]
		FROM visitor_logs WHERE created_at >= $1 AND lat IS NOT NULL
		GROUP BY country, city ORDER BY 3 DESC LIMIT 1000`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (MapPoint, error) {
		var m MapPoint
		var recent []string
		err := row.Scan(&m.Country, &m.City, &m.Visitors, &m.Visits, &m.LastVisit, &m.Lat, &m.Lng, &recent)
		seen := map[string]bool{}
		m.Pages = []string{}
		for _, pg := range recent { // most recent first, without repeats
			if !seen[pg] && len(m.Pages) < 5 {
				seen[pg] = true
				m.Pages = append(m.Pages, pg)
			}
		}
		return m, err
	})
}

func (p *Postgres) labelCounts(ctx context.Context, sql string, args ...any) ([]PageRow, error) {
	rows, err := p.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PageRow, error) {
		var r PageRow
		err := row.Scan(&r.Label, &r.Visits, &r.Visitors)
		return r, err
	})
}

func (p *Postgres) AnalyticsPages(ctx context.Context, since time.Time, limit int) ([]PageRow, error) {
	return p.labelCounts(ctx, `SELECT page_url, count(*), count(DISTINCT ip_hash) FROM visitor_logs
		WHERE created_at >= $1 GROUP BY page_url ORDER BY 2 DESC, 1 LIMIT $2`, since, limit)
}

func (p *Postgres) AnalyticsDevices(ctx context.Context, since time.Time) ([]PageRow, error) {
	return p.labelCounts(ctx, `SELECT device_type, count(*), count(DISTINCT ip_hash) FROM visitor_logs
		WHERE created_at >= $1 GROUP BY device_type ORDER BY 3 DESC`, since)
}

// AnalyticsReferrers counts where visits started: the referring domain, or ""
// for people who typed the address or used a bookmark.
func (p *Postgres) AnalyticsReferrers(ctx context.Context, since time.Time, limit int) ([]PageRow, error) {
	return p.labelCounts(ctx, `SELECT referrer_host, count(*), count(DISTINCT ip_hash) FROM visitor_logs
		WHERE created_at >= $1 AND entry GROUP BY referrer_host ORDER BY 3 DESC, 2 DESC, 1 LIMIT $2`, since, limit)
}
