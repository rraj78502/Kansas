package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// UniversityRequirement is what one university asks of Nepali applicants.
// Nil and empty fields mean "not known yet".
type UniversityRequirement struct {
	ProviderID     string     `json:"providerId"`
	ProviderName   string     `json:"providerName"`
	Partner        bool       `json:"partner"`
	UGMinPercent   *float64   `json:"ugMinPercent"`
	UGMinGPA       *float64   `json:"ugMinGpa"`
	UGFoundation   string     `json:"ugFoundation"` // "" | direct | below_min | always
	PGMinPercent   *float64   `json:"pgMinPercent"`
	PGMinGPA       *float64   `json:"pgMinGpa"`
	PGThreeYearOK  *bool      `json:"pgThreeYearOk"`
	IELTSUGOverall *float64   `json:"ieltsUgOverall"`
	IELTSUGMin     *float64   `json:"ieltsUgMin"`
	IELTSPGOverall *float64   `json:"ieltsPgOverall"`
	IELTSPGMin     *float64   `json:"ieltsPgMin"`
	EnglishWaiver  string     `json:"englishWaiver"`
	OtherTests     string     `json:"otherTests"`
	FeeUGMin       *int       `json:"feeUgMin"`
	FeeUGMax       *int       `json:"feeUgMax"`
	FeePGMin       *int       `json:"feePgMin"`
	FeePGMax       *int       `json:"feePgMax"`
	Deposit        *int       `json:"deposit"`
	Scholarships   string     `json:"scholarships"`
	Intakes        string     `json:"intakes"`
	Deadlines      string     `json:"deadlines"`
	NepalURL       string     `json:"nepalUrl"`
	Notes          string     `json:"notes"`
	VerifiedOn     *string    `json:"verifiedOn"` // YYYY-MM-DD
	UpdatedBy      string     `json:"updatedBy"`
	UpdatedAt      *time.Time `json:"updatedAt"`
}

// University is a UCAS provider with its course counts and saved requirements.
type University struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Town        string                 `json:"town"`
	Courses     int                    `json:"courses"`
	UGCourses   int                    `json:"ugCourses"`
	PGCourses   int                    `json:"pgCourses"`
	Website     string                 `json:"website"`
	UCASCode    string                 `json:"ucasCode"`
	UKPRN       string                 `json:"ukprn"`
	Region      string                 `json:"region"`
	Alias       string                 `json:"alias"`
	Requirement *UniversityRequirement `json:"requirement"`
	// IntlScholarships counts UCAS-listed awards open to international
	// students; Scholarships lists every award, on the single-university view.
	IntlScholarships int           `json:"intlScholarships"`
	Scholarships     []Scholarship `json:"scholarships,omitempty"`
}

// Scholarship is an award from the UCAS scholarship data.
type Scholarship struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Nationalities []string `json:"nationalities"`
	Levels        []string `json:"levels"`
	Value         string   `json:"value"`
	AmountMin     *int     `json:"amountMin"`
	AmountMax     *int     `json:"amountMax"`
	Deadline      *string  `json:"deadline"` // YYYY-MM-DD
	Places        string   `json:"places"`
}

// scholarships lists a university's awards, largest first. With intlOnly,
// only those open to international students at level ("" for any).
func (p *Postgres) scholarships(ctx context.Context, providerID, level string, intlOnly bool) ([]Scholarship, error) {
	rows, err := p.pool.Query(ctx, `SELECT id, name, nationalities, levels, value_text, amount_min, amount_max,
			to_char(deadline, 'YYYY-MM-DD'), places
		FROM ucas_scholarships
		WHERE provider_id = $1 AND (NOT $3 OR 'International' = ANY (nationalities)) AND ($2 = '' OR $2 = ANY (levels))
		ORDER BY coalesce(amount_max, amount_min) DESC NULLS LAST, name`, providerID, level, intlOnly)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Scholarship, error) {
		var s Scholarship
		err := row.Scan(&s.ID, &s.Name, &s.Nationalities, &s.Levels, &s.Value, &s.AmountMin, &s.AmountMax, &s.Deadline, &s.Places)
		return s, err
	})
	if list == nil {
		list = []Scholarship{}
	}
	return list, err
}

type UniversityStore interface {
	ListUniversities(ctx context.Context) ([]University, error)
	GetUniversity(ctx context.Context, id string) (University, error)
	SaveUniversityRequirement(ctx context.Context, r UniversityRequirement, by int64) (UniversityRequirement, error)
	DeleteUniversityRequirement(ctx context.Context, id string) error
}

const reqCols = `r.provider_id, r.provider_name, r.partner, r.ug_min_percent::float8, r.ug_min_gpa::float8, r.ug_foundation,
	r.pg_min_percent::float8, r.pg_min_gpa::float8, r.pg_three_year_ok, r.ielts_ug_overall::float8, r.ielts_ug_min::float8,
	r.ielts_pg_overall::float8, r.ielts_pg_min::float8, r.english_waiver, r.other_tests, r.fee_ug_min, r.fee_ug_max,
	r.fee_pg_min, r.fee_pg_max, r.deposit_gbp, r.scholarships, r.intakes, r.deadlines, r.nepal_url, r.notes,
	to_char(r.verified_on, 'YYYY-MM-DD'), coalesce(u.name, ''), r.updated_at`

// universitySelect lists every provider in the course data plus any saved
// requirement whose provider has since left it.
const universitySelect = `WITH p AS (
		SELECT provider_id, max(provider_name) AS name, max(provider_town) AS town, count(*) AS n,
			count(*) FILTER (WHERE study_level = 'Undergraduate') AS ug,
			count(*) FILTER (WHERE study_level = 'Postgraduate') AS pg
		FROM ucas_courses GROUP BY provider_id)
	SELECT coalesce(p.provider_id, r.provider_id), coalesce(p.name, r.provider_name), coalesce(p.town, ''),
		coalesce(p.n, 0), coalesce(p.ug, 0), coalesce(p.pg, 0),
		coalesce(v.website, ''), coalesce(v.ucas_code, ''), coalesce(v.ukprn, ''), coalesce(v.region, ''), coalesce(v.alias, ''),
		(SELECT count(*) FROM ucas_scholarships s WHERE s.provider_id = coalesce(p.provider_id, r.provider_id)
			AND 'International' = ANY (s.nationalities)),
		r.provider_id IS NOT NULL, ` + reqCols + `
	FROM p FULL JOIN university_requirements r ON r.provider_id = p.provider_id
	LEFT JOIN ucas_providers v ON v.provider_id = coalesce(p.provider_id, r.provider_id)
	LEFT JOIN admin_users u ON u.id = r.updated_by`

func scanUniversity(row pgx.Row) (University, error) {
	var u University
	var has bool
	var r UniversityRequirement
	var rid, rname, foundation, waiver, other, schol, intakes, deadlines, url, notes, by *string
	var partner *bool
	err := row.Scan(&u.ID, &u.Name, &u.Town, &u.Courses, &u.UGCourses, &u.PGCourses,
		&u.Website, &u.UCASCode, &u.UKPRN, &u.Region, &u.Alias, &u.IntlScholarships, &has,
		&rid, &rname, &partner, &r.UGMinPercent, &r.UGMinGPA, &foundation,
		&r.PGMinPercent, &r.PGMinGPA, &r.PGThreeYearOK, &r.IELTSUGOverall, &r.IELTSUGMin,
		&r.IELTSPGOverall, &r.IELTSPGMin, &waiver, &other, &r.FeeUGMin, &r.FeeUGMax,
		&r.FeePGMin, &r.FeePGMax, &r.Deposit, &schol, &intakes, &deadlines, &url, &notes,
		&r.VerifiedOn, &by, &r.UpdatedAt)
	if err != nil || !has {
		return u, err
	}
	s := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	r.ProviderID, r.ProviderName, r.UGFoundation = s(rid), s(rname), s(foundation)
	r.EnglishWaiver, r.OtherTests, r.Scholarships = s(waiver), s(other), s(schol)
	r.Intakes, r.Deadlines, r.NepalURL, r.Notes, r.UpdatedBy = s(intakes), s(deadlines), s(url), s(notes), s(by)
	r.Partner = partner != nil && *partner
	u.Requirement = &r
	return u, nil
}

func (p *Postgres) ListUniversities(ctx context.Context) ([]University, error) {
	rows, err := p.pool.Query(ctx, universitySelect+` ORDER BY 2`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (University, error) { return scanUniversity(row) })
}

func (p *Postgres) GetUniversity(ctx context.Context, id string) (University, error) {
	u, err := scanUniversity(p.pool.QueryRow(ctx, universitySelect+` WHERE coalesce(p.provider_id, r.provider_id) = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, err
	}
	u.Scholarships, err = p.scholarships(ctx, u.ID, "", false)
	return u, err
}

func (p *Postgres) SaveUniversityRequirement(ctx context.Context, r UniversityRequirement, by int64) (UniversityRequirement, error) {
	_, err := p.pool.Exec(ctx, `INSERT INTO university_requirements (provider_id, provider_name, partner,
			ug_min_percent, ug_min_gpa, ug_foundation, pg_min_percent, pg_min_gpa, pg_three_year_ok,
			ielts_ug_overall, ielts_ug_min, ielts_pg_overall, ielts_pg_min, english_waiver, other_tests,
			fee_ug_min, fee_ug_max, fee_pg_min, fee_pg_max, deposit_gbp, scholarships, intakes, deadlines,
			nepal_url, notes, verified_on, updated_by, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26::date,$27, now())
		ON CONFLICT (provider_id) DO UPDATE SET provider_name = EXCLUDED.provider_name, partner = EXCLUDED.partner,
			ug_min_percent = EXCLUDED.ug_min_percent, ug_min_gpa = EXCLUDED.ug_min_gpa, ug_foundation = EXCLUDED.ug_foundation,
			pg_min_percent = EXCLUDED.pg_min_percent, pg_min_gpa = EXCLUDED.pg_min_gpa, pg_three_year_ok = EXCLUDED.pg_three_year_ok,
			ielts_ug_overall = EXCLUDED.ielts_ug_overall, ielts_ug_min = EXCLUDED.ielts_ug_min,
			ielts_pg_overall = EXCLUDED.ielts_pg_overall, ielts_pg_min = EXCLUDED.ielts_pg_min,
			english_waiver = EXCLUDED.english_waiver, other_tests = EXCLUDED.other_tests,
			fee_ug_min = EXCLUDED.fee_ug_min, fee_ug_max = EXCLUDED.fee_ug_max, fee_pg_min = EXCLUDED.fee_pg_min,
			fee_pg_max = EXCLUDED.fee_pg_max, deposit_gbp = EXCLUDED.deposit_gbp, scholarships = EXCLUDED.scholarships,
			intakes = EXCLUDED.intakes, deadlines = EXCLUDED.deadlines, nepal_url = EXCLUDED.nepal_url,
			notes = EXCLUDED.notes, verified_on = EXCLUDED.verified_on, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		r.ProviderID, r.ProviderName, r.Partner, r.UGMinPercent, r.UGMinGPA, r.UGFoundation, r.PGMinPercent, r.PGMinGPA,
		r.PGThreeYearOK, r.IELTSUGOverall, r.IELTSUGMin, r.IELTSPGOverall, r.IELTSPGMin, r.EnglishWaiver, r.OtherTests,
		r.FeeUGMin, r.FeeUGMax, r.FeePGMin, r.FeePGMax, r.Deposit, r.Scholarships, r.Intakes, r.Deadlines,
		r.NepalURL, r.Notes, r.VerifiedOn, by)
	if err != nil {
		return r, err
	}
	u, err := p.GetUniversity(ctx, r.ProviderID)
	if err != nil || u.Requirement == nil {
		return r, err
	}
	return *u.Requirement, nil
}

func (p *Postgres) DeleteUniversityRequirement(ctx context.Context, id string) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM university_requirements WHERE provider_id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
