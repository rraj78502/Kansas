package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// CourseQuery filters the UK course list. Empty fields don't filter.
type CourseQuery struct {
	Text          string // words matched against title, subjects and university
	Level         string // Undergraduate | Postgraduate
	Year          int
	Mode          string // Full-time | Part-time | Distance learning
	Country       string // England | Scotland | Wales | Northern Ireland | Outside of the UK
	Provider      string // exact university name
	International bool   // only courses open to International (Non-EU) applicants
	Partner       bool   // only partner universities (university_requirements.partner)
	Saved         bool   // only universities with saved requirements
	MaxPoints     int    // the student's UCAS points: courses whose lowest listed offer is at most this
	Sort          string // relevance | title | university | points
	Limit, Offset int
}

// Course is one course option, as listed in search results.
type Course struct {
	ID            string   `json:"id"`
	CourseID      string   `json:"courseId"`
	Title         string   `json:"title"`
	Code          string   `json:"code"`
	Level         string   `json:"level"`
	Year          int      `json:"year"`
	ProviderID    string   `json:"providerId"`
	Provider      string   `json:"provider"`
	Town          string   `json:"town"`
	Campus        string   `json:"campus"`
	Region        string   `json:"region"`
	Country       string   `json:"country"`
	Qualification string   `json:"qualification"`
	Mode          string   `json:"mode"`
	StartMonth    string   `json:"startMonth"`
	StartYear     *int     `json:"startYear"`
	Duration      string   `json:"duration"`
	TariffMin     *int     `json:"tariffMin"`
	TariffMax     *int     `json:"tariffMax"`
	International bool     `json:"international"`
	Subjects      []string `json:"subjects"`
}

// EntryRequirement is one accepted qualification and its offer.
type EntryRequirement struct {
	Name         string `json:"name"`
	Grades       string `json:"grades"`
	Requirements string `json:"requirements"`
}

// CourseDetail adds what only the full record has.
type CourseDetail struct {
	Course
	QualificationFull string             `json:"qualificationFull"`
	Entry             []EntryRequirement `json:"entry"`
	NotAccepted       []string           `json:"notAccepted"`
	Vacancies         []string           `json:"vacancies"`
	Lat               *float64           `json:"lat"`
	Lng               *float64           `json:"lng"`
	ImportedAt        time.Time          `json:"importedAt"`
	// Scholarships at this university open to international students at
	// this level.
	Scholarships []Scholarship `json:"scholarships"`
}

type CourseFacet struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// CourseFilters lists the values the filters can take, with course counts.
type CourseFilters struct {
	Providers []CourseFacet `json:"providers"`
	Countries []CourseFacet `json:"countries"`
	Modes     []CourseFacet `json:"modes"`
	Years     []CourseFacet `json:"years"`
	Levels    []CourseFacet `json:"levels"`
	Total     int           `json:"total"`
	Imported  *time.Time    `json:"imported"`
}

type CourseStore interface {
	SearchCourses(ctx context.Context, q CourseQuery) ([]Course, int, error)
	GetCourse(ctx context.Context, id string) (CourseDetail, error)
	CourseFilters(ctx context.Context) (CourseFilters, error)
}

const courseCols = `id, course_id, title, coalesce(application_code, ''), study_level, academic_year,
	provider_id, provider_name, provider_town, campus, region, country, qualification, study_mode,
	start_month, start_year, duration_text, tariff_min, tariff_max, international, subjects`

func scanCourse(row pgx.Row, extra ...any) (Course, error) {
	var c Course
	var year int16
	var startYear *int16
	dest := append([]any{&c.ID, &c.CourseID, &c.Title, &c.Code, &c.Level, &year,
		&c.ProviderID, &c.Provider, &c.Town, &c.Campus, &c.Region, &c.Country, &c.Qualification, &c.Mode,
		&c.StartMonth, &startYear, &c.Duration, &c.TariffMin, &c.TariffMax, &c.International, &c.Subjects}, extra...)
	err := row.Scan(dest...)
	c.Year = int(year)
	if startYear != nil {
		y := int(*startYear)
		c.StartYear = &y
	}
	if c.Subjects == nil {
		c.Subjects = []string{}
	}
	return c, err
}

func (p *Postgres) SearchCourses(ctx context.Context, q CourseQuery) ([]Course, int, error) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	rank := "0"
	if q.Text != "" {
		t := arg(q.Text)
		where = append(where, "search @@ websearch_to_tsquery('english', "+t+")")
		rank = "ts_rank(search, websearch_to_tsquery('english', " + t + "))"
	}
	for col, v := range map[string]string{"study_level": q.Level, "study_mode": q.Mode, "country": q.Country, "provider_name": q.Provider} {
		if v != "" {
			where = append(where, col+" = "+arg(v))
		}
	}
	if q.Year > 0 {
		where = append(where, "academic_year = "+arg(q.Year))
	}
	if q.International {
		where = append(where, "international")
	}
	if q.Partner {
		where = append(where, "provider_id IN (SELECT provider_id FROM university_requirements WHERE partner)")
	} else if q.Saved {
		where = append(where, "provider_id IN (SELECT provider_id FROM university_requirements)")
	}
	if q.MaxPoints > 0 {
		where = append(where, "tariff_min IS NOT NULL AND tariff_min <= "+arg(q.MaxPoints))
	}
	cond := ""
	if len(where) > 0 {
		cond = "WHERE " + strings.Join(where, " AND ")
	}
	order := map[string]string{
		"title":      "title, provider_name",
		"university": "provider_name, title",
		"points":     "tariff_min NULLS LAST, title",
	}[q.Sort]
	if order == "" {
		order = "title, provider_name"
		if q.Text != "" {
			order = "rank DESC, title, provider_name"
		}
	}
	limit, offset := arg(q.Limit), arg(q.Offset)
	rows, err := p.pool.Query(ctx, `SELECT `+courseCols+`, `+rank+` AS rank, count(*) OVER ()
		FROM ucas_courses `+cond+` ORDER BY `+order+`, id LIMIT `+limit+` OFFSET `+offset, args...)
	if err != nil {
		return nil, 0, err
	}
	total := 0
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Course, error) {
		var rank float32
		return scanCourse(row, &rank, &total)
	})
	if err != nil {
		return nil, 0, err
	}
	if len(list) == 0 && q.Offset > 0 {
		// Past the last page: still report how many there are.
		if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM ucas_courses `+cond, args[:len(args)-2]...).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return list, total, nil
}

func (p *Postgres) GetCourse(ctx context.Context, id string) (CourseDetail, error) {
	var d CourseDetail
	var raw []byte
	c, err := scanCourse(p.pool.QueryRow(ctx, `SELECT `+courseCols+`, qualification_full, lat, lng, imported_at, data
		FROM ucas_courses WHERE id = $1`, id), &d.QualificationFull, &d.Lat, &d.Lng, &d.ImportedAt, &raw)
	if err == pgx.ErrNoRows {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.Course = c
	var doc struct {
		Entry []struct {
			Name        string `json:"name"`
			NotAccepted bool   `json:"notAccepted"`
			Offer       struct {
				Grades       string `json:"grades"`
				Requirements string `json:"requirements"`
			} `json:"offer"`
		} `json:"academicEntryRequirements"`
		Vacancies []string `json:"vacancies"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return d, err
	}
	d.Entry, d.NotAccepted, d.Vacancies = []EntryRequirement{}, []string{}, doc.Vacancies
	if d.Vacancies == nil {
		d.Vacancies = []string{}
	}
	for _, e := range doc.Entry {
		// Accepted qualifications are kept even without grades: knowing
		// which ones a course takes is still useful.
		if e.NotAccepted {
			d.NotAccepted = append(d.NotAccepted, e.Name)
		} else if e.Name != "" {
			d.Entry = append(d.Entry, EntryRequirement{Name: e.Name,
				Grades: strings.TrimSpace(e.Offer.Grades), Requirements: strings.TrimSpace(e.Offer.Requirements)})
		}
	}
	d.Scholarships, err = p.scholarships(ctx, d.ProviderID, d.Level, true)
	return d, err
}

func (p *Postgres) CourseFilters(ctx context.Context) (CourseFilters, error) {
	var f CourseFilters
	facet := func(expr, order string) ([]CourseFacet, error) {
		rows, err := p.pool.Query(ctx, `SELECT `+expr+`::text, count(*) FROM ucas_courses
			WHERE `+expr+`::text <> '' GROUP BY 1 ORDER BY `+order)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CourseFacet, error) {
			var c CourseFacet
			err := row.Scan(&c.Value, &c.Count)
			return c, err
		})
	}
	var err error
	if f.Providers, err = facet("provider_name", "1"); err != nil {
		return f, err
	}
	if f.Countries, err = facet("country", "2 DESC"); err != nil {
		return f, err
	}
	if f.Modes, err = facet("study_mode", "2 DESC"); err != nil {
		return f, err
	}
	if f.Years, err = facet("academic_year", "1"); err != nil {
		return f, err
	}
	if f.Levels, err = facet("study_level", "2 DESC"); err != nil {
		return f, err
	}
	err = p.pool.QueryRow(ctx, `SELECT count(*), max(imported_at) FROM ucas_courses`).Scan(&f.Total, &f.Imported)
	return f, err
}
