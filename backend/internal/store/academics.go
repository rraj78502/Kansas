package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Qualification is one level of a student's education. Nil numbers and empty
// strings mean "not given".
type Qualification struct {
	Status       string   `json:"status"` // completed | studying | awaiting
	Board        string   `json:"board"`  // exam board or university code
	Institution  string   `json:"institution"`
	Programme    string   `json:"programme"` // stream (+2) or degree name
	StartYear    *int     `json:"startYear"`
	EndYear      *int     `json:"endYear"` // passed, or expected
	GPA          *float64 `json:"gpa"`     // out of 4
	Percent      *float64 `json:"percent"`
	Result       string   `json:"result"`       // grades or division as written, e.g. "First division", "AAB"
	EnglishGrade string   `json:"englishGrade"` // grade in the English subject (SEE, +2)
	Years        *int     `json:"years"`        // course length (degrees)
	Backlogs     *int     `json:"backlogs"`     // back papers / re-sits (degrees)
	Notes        string   `json:"notes"`
}

// EnglishTest is an English language test taken or booked.
type EnglishTest struct {
	Test      string   `json:"test"`   // ielts | ielts_ukvi | pte | toefl | duolingo | other
	Name      string   `json:"name"`   // for "other"
	Status    string   `json:"status"` // taken | booked
	Date      string   `json:"date"`   // YYYY-MM-DD
	Overall   *float64 `json:"overall"`
	Listening *float64 `json:"listening"`
	Reading   *float64 `json:"reading"`
	Writing   *float64 `json:"writing"`
	Speaking  *float64 `json:"speaking"`
}

// Academics is a student's whole academic record.
type Academics struct {
	SEE          *Qualification `json:"see"`
	Plus2        *Qualification `json:"plus2"`
	Bachelor     *Qualification `json:"bachelor"`
	Master       *Qualification `json:"master"`
	EnglishTests []EnglishTest  `json:"englishTests"`
	Gaps         string         `json:"gaps"` // gaps since study, and work experience
	UpdatedAt    *time.Time     `json:"updatedAt"`
}

type AcademicStore interface {
	GetAcademics(ctx context.Context, studentID int64) (Academics, error)
	SaveAcademics(ctx context.Context, studentID int64, a Academics) (Academics, error)
}

// GetAcademics returns the student's record, or an empty one.
func (p *Postgres) GetAcademics(ctx context.Context, studentID int64) (Academics, error) {
	var (
		raw []byte
		at  time.Time
	)
	err := p.pool.QueryRow(ctx, `SELECT data, updated_at FROM student_academics WHERE student_id = $1`, studentID).Scan(&raw, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return Academics{EnglishTests: []EnglishTest{}}, nil
	}
	if err != nil {
		return Academics{}, err
	}
	var a Academics
	if err := json.Unmarshal(raw, &a); err != nil {
		return Academics{}, err
	}
	if a.EnglishTests == nil {
		a.EnglishTests = []EnglishTest{}
	}
	a.UpdatedAt = &at
	return a, nil
}

func (p *Postgres) SaveAcademics(ctx context.Context, studentID int64, a Academics) (Academics, error) {
	a.UpdatedAt = nil
	if a.EnglishTests == nil {
		a.EnglishTests = []EnglishTest{}
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return Academics{}, err
	}
	var at time.Time
	err = p.pool.QueryRow(ctx, `INSERT INTO student_academics (student_id, data) VALUES ($1, $2)
		ON CONFLICT (student_id) DO UPDATE SET data = EXCLUDED.data, updated_at = now()
		RETURNING updated_at`, studentID, raw).Scan(&at)
	if err != nil {
		return Academics{}, err
	}
	a.UpdatedAt = &at
	return a, nil
}
