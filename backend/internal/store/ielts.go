package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rraj78502/Kansas/backend/internal/ielts"
)

type IELTSBook struct {
	ID        int64       `json:"id"`
	Kind      string      `json:"kind"` // academic | general
	Number    int         `json:"number"`
	Title     string      `json:"title"`
	Year      *int        `json:"year"`
	Published bool        `json:"published"`
	Tests     []IELTSTest `json:"tests"`
}

type IELTSTest struct {
	ID       int64             `json:"id"`
	BookID   int64             `json:"bookId"`
	Number   int               `json:"number"`
	Title    string            `json:"title"`
	Sections []IELTSSectionRef `json:"sections"`
}

type IELTSSectionRef struct {
	ID        int64  `json:"id"`
	Skill     string `json:"skill"`
	Part      int    `json:"part"`
	Title     string `json:"title"`
	Published bool   `json:"published"`
}

// IELTSTestInfo locates a test: its book and numbers.
type IELTSTestInfo struct {
	TestID     int64  `json:"testId"`
	BookID     int64  `json:"bookId"`
	Kind       string `json:"kind"`
	BookNumber int    `json:"bookNumber"`
	BookTitle  string `json:"bookTitle"`
	Year       *int   `json:"year"`
	TestNumber int    `json:"testNumber"`
	Title      string `json:"title"`
	Published  bool   `json:"published"` // the book is published
}

type IELTSSection struct {
	ID        int64         `json:"id"`
	TestID    int64         `json:"testId"`
	Skill     string        `json:"skill"`
	Part      int           `json:"part"`
	Data      ielts.Section `json:"data"`
	Published bool          `json:"published"`
	UpdatedBy string        `json:"updatedBy"`
	UpdatedAt time.Time     `json:"updatedAt"`
	// Set by ListPublishedIELTSSections.
	Test *IELTSTestInfo `json:"test,omitempty"`
}

type IELTSFeedback struct {
	ID         int64           `json:"id"`
	SectionID  int64           `json:"sectionId"`
	Kind       string          `json:"kind"`
	Input      json.RawMessage `json:"input"`
	Status     string          `json:"status"`
	Result     json.RawMessage `json:"result"`
	Band       *float64        `json:"band"`
	Error      string          `json:"error,omitempty"`
	CreatedAt  time.Time       `json:"createdAt"`
	FinishedAt *time.Time      `json:"finishedAt"`
}

type IELTSStarred struct {
	Word       string    `json:"word"`
	Definition string    `json:"definition"`
	Context    string    `json:"context"`
	SectionID  *int64    `json:"sectionId"`
	Source     string    `json:"source"` // e.g. "/ielts/practice/academic/1/1/reading/2"
	SourceName string    `json:"sourceName"`
	StarredAt  time.Time `json:"starredAt"`
}

type IELTSLast struct {
	Path      string    `json:"path"`
	Label     string    `json:"label"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type IELTSStore interface {
	ListIELTSLibrary(ctx context.Context, publishedOnly bool) ([]IELTSBook, error)
	SaveIELTSBook(ctx context.Context, b IELTSBook) (IELTSBook, error)
	DeleteIELTSBook(ctx context.Context, id int64) error
	SaveIELTSTest(ctx context.Context, t IELTSTest) (IELTSTest, error)
	DeleteIELTSTest(ctx context.Context, id int64) error
	GetIELTSTestInfo(ctx context.Context, kind string, book, test int) (IELTSTestInfo, error)
	GetIELTSTestInfoByID(ctx context.Context, testID int64) (IELTSTestInfo, error)
	ListIELTSSections(ctx context.Context, testID int64) ([]IELTSSection, error)
	GetIELTSSection(ctx context.Context, testID int64, skill string, part int) (IELTSSection, error)
	GetIELTSSectionByID(ctx context.Context, id int64) (IELTSSection, error)
	SaveIELTSSection(ctx context.Context, s IELTSSection, by int64) (IELTSSection, error)
	DeleteIELTSSection(ctx context.Context, id int64) error
	ListPublishedIELTSSections(ctx context.Context, skill string) ([]IELTSSection, error)

	GetIELTSAnswers(ctx context.Context, studentID, testID int64) (map[string]map[string]string, error)
	SaveIELTSAnswers(ctx context.Context, studentID, testID int64, skill string, answers map[string]string) error
	GetIELTSNotes(ctx context.Context, studentID, sectionID int64) (json.RawMessage, error)
	SaveIELTSNotes(ctx context.Context, studentID, sectionID int64, notes json.RawMessage) error
	GetIELTSDraft(ctx context.Context, studentID, sectionID int64) (string, error)
	SaveIELTSDraft(ctx context.Context, studentID, sectionID int64, body string) error

	CreateIELTSFeedback(ctx context.Context, studentID, sectionID int64, kind string, input json.RawMessage) (IELTSFeedback, error)
	FinishIELTSFeedback(ctx context.Context, id int64, result json.RawMessage, band *float64, status, errText string) error
	GetIELTSFeedback(ctx context.Context, id, studentID int64) (IELTSFeedback, error)
	ListIELTSFeedback(ctx context.Context, studentID, sectionID int64, limit int) ([]IELTSFeedback, error)
	LatestIELTSFeedbackForTest(ctx context.Context, studentID, testID int64) (map[int64]IELTSFeedback, error)
	CountIELTSFeedbackSince(ctx context.Context, studentID int64, kind string, since time.Time) (int, error)

	ListIELTSStarred(ctx context.Context, studentID int64) ([]IELTSStarred, error)
	StarIELTSWord(ctx context.Context, studentID int64, s IELTSStarred) error
	UnstarIELTSWord(ctx context.Context, studentID int64, word string) error
	GetIELTSDictionary(ctx context.Context, word string) (json.RawMessage, error)
	SaveIELTSDictionary(ctx context.Context, word string, data json.RawMessage) error
	GetIELTSLast(ctx context.Context, studentID int64) (*IELTSLast, error)
	SaveIELTSLast(ctx context.Context, studentID int64, path, label string) error
	ListIELTSAttempts(ctx context.Context, studentID int64) ([]IELTSAttempt, error)
}

// IELTSAttempt is a test the student has started.
type IELTSAttempt struct {
	IELTSTestInfo
	UpdatedAt time.Time `json:"updatedAt"`
}

func (p *Postgres) ListIELTSLibrary(ctx context.Context, publishedOnly bool) ([]IELTSBook, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT b.id, b.kind, b.number, b.title, b.year, b.published, t.id, t.number, t.title,
		       s.id, s.skill, s.part, COALESCE(s.data->>'title', ''), s.published
		FROM ielts_books b
		LEFT JOIN ielts_tests t ON t.book_id = b.id
		LEFT JOIN ielts_sections s ON s.test_id = t.id AND (s.published OR NOT $1)
		WHERE b.published OR NOT $1
		ORDER BY b.kind, b.number DESC, t.number, array_position(ARRAY['listening','reading','writing','speaking'], s.skill), s.part`, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var books []IELTSBook
	for rows.Next() {
		var (
			b              IELTSBook
			tID, tNum      *int64
			tTitle         *string
			sID            *int64
			sSkill, sTitle *string
			sPart          *int
			sPub           *bool
		)
		if err := rows.Scan(&b.ID, &b.Kind, &b.Number, &b.Title, &b.Year, &b.Published, &tID, &tNum, &tTitle,
			&sID, &sSkill, &sPart, &sTitle, &sPub); err != nil {
			return nil, err
		}
		if len(books) == 0 || books[len(books)-1].ID != b.ID {
			b.Tests = []IELTSTest{}
			books = append(books, b)
		}
		cur := &books[len(books)-1]
		if tID == nil {
			continue
		}
		if len(cur.Tests) == 0 || cur.Tests[len(cur.Tests)-1].ID != *tID {
			cur.Tests = append(cur.Tests, IELTSTest{ID: *tID, BookID: b.ID, Number: int(*tNum), Title: *tTitle, Sections: []IELTSSectionRef{}})
		}
		if sID != nil {
			t := &cur.Tests[len(cur.Tests)-1]
			t.Sections = append(t.Sections, IELTSSectionRef{ID: *sID, Skill: *sSkill, Part: *sPart, Title: *sTitle, Published: *sPub})
		}
	}
	return books, rows.Err()
}

func (p *Postgres) SaveIELTSBook(ctx context.Context, b IELTSBook) (IELTSBook, error) {
	var err error
	if b.ID == 0 {
		err = p.pool.QueryRow(ctx, `INSERT INTO ielts_books (kind, number, title, year, published) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			b.Kind, b.Number, b.Title, b.Year, b.Published).Scan(&b.ID)
	} else {
		var tag pgconnTag
		tag, err = p.pool.Exec(ctx, `UPDATE ielts_books SET kind=$2, number=$3, title=$4, year=$5, published=$6 WHERE id=$1`,
			b.ID, b.Kind, b.Number, b.Title, b.Year, b.Published)
		if err == nil && tag.RowsAffected() == 0 {
			err = ErrNotFound
		}
	}
	if isUniqueViolation(err) {
		return b, ErrConflict
	}
	return b, err
}

func (p *Postgres) DeleteIELTSBook(ctx context.Context, id int64) error {
	return p.execOne(ctx, `DELETE FROM ielts_books WHERE id = $1`, id)
}

func (p *Postgres) SaveIELTSTest(ctx context.Context, t IELTSTest) (IELTSTest, error) {
	var err error
	if t.ID == 0 {
		err = p.pool.QueryRow(ctx, `INSERT INTO ielts_tests (book_id, number, title) VALUES ($1,$2,$3) RETURNING id`,
			t.BookID, t.Number, t.Title).Scan(&t.ID)
	} else {
		var tag pgconnTag
		tag, err = p.pool.Exec(ctx, `UPDATE ielts_tests SET number=$2, title=$3 WHERE id=$1`, t.ID, t.Number, t.Title)
		if err == nil && tag.RowsAffected() == 0 {
			err = ErrNotFound
		}
	}
	if isUniqueViolation(err) {
		return t, ErrConflict
	}
	if isForeignKeyViolation(err) {
		return t, ErrNotFound
	}
	return t, err
}

func (p *Postgres) DeleteIELTSTest(ctx context.Context, id int64) error {
	return p.execOne(ctx, `DELETE FROM ielts_tests WHERE id = $1`, id)
}

const testInfoSelect = `SELECT t.id, b.id, b.kind, b.number, b.title, b.year, t.number, t.title, b.published
	FROM ielts_tests t JOIN ielts_books b ON b.id = t.book_id `

func scanTestInfo(row pgx.Row) (IELTSTestInfo, error) {
	var i IELTSTestInfo
	err := row.Scan(&i.TestID, &i.BookID, &i.Kind, &i.BookNumber, &i.BookTitle, &i.Year, &i.TestNumber, &i.Title, &i.Published)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, ErrNotFound
	}
	return i, err
}

func (p *Postgres) GetIELTSTestInfo(ctx context.Context, kind string, book, test int) (IELTSTestInfo, error) {
	return scanTestInfo(p.pool.QueryRow(ctx, testInfoSelect+`WHERE b.kind = $1 AND b.number = $2 AND t.number = $3`, kind, book, test))
}

func (p *Postgres) GetIELTSTestInfoByID(ctx context.Context, testID int64) (IELTSTestInfo, error) {
	return scanTestInfo(p.pool.QueryRow(ctx, testInfoSelect+`WHERE t.id = $1`, testID))
}

const sectionSelect = `SELECT s.id, s.test_id, s.skill, s.part, s.data, s.published, COALESCE(u.name, ''), s.updated_at
	FROM ielts_sections s LEFT JOIN admin_users u ON u.id = s.updated_by `

func scanSection(row pgx.Row, extra ...any) (IELTSSection, error) {
	var (
		s   IELTSSection
		raw []byte
	)
	err := row.Scan(append([]any{&s.ID, &s.TestID, &s.Skill, &s.Part, &raw, &s.Published, &s.UpdatedBy, &s.UpdatedAt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(raw, &s.Data)
}

func (p *Postgres) ListIELTSSections(ctx context.Context, testID int64) ([]IELTSSection, error) {
	rows, err := p.pool.Query(ctx, sectionSelect+`WHERE s.test_id = $1
		ORDER BY array_position(ARRAY['listening','reading','writing','speaking'], s.skill), s.part`, testID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IELTSSection
	for rows.Next() {
		s, err := scanSection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *Postgres) GetIELTSSection(ctx context.Context, testID int64, skill string, part int) (IELTSSection, error) {
	return scanSection(p.pool.QueryRow(ctx, sectionSelect+`WHERE s.test_id = $1 AND s.skill = $2 AND s.part = $3`, testID, skill, part))
}

func (p *Postgres) GetIELTSSectionByID(ctx context.Context, id int64) (IELTSSection, error) {
	return scanSection(p.pool.QueryRow(ctx, sectionSelect+`WHERE s.id = $1`, id))
}

func (p *Postgres) SaveIELTSSection(ctx context.Context, s IELTSSection, by int64) (IELTSSection, error) {
	raw, err := json.Marshal(s.Data)
	if err != nil {
		return s, err
	}
	var id int64
	err = p.pool.QueryRow(ctx, `INSERT INTO ielts_sections (test_id, skill, part, data, published, updated_by) VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (test_id, skill, part) DO UPDATE SET data = EXCLUDED.data, published = EXCLUDED.published,
			updated_by = EXCLUDED.updated_by, updated_at = now()
		RETURNING id`, s.TestID, s.Skill, s.Part, raw, s.Published, nullID(by)).Scan(&id)
	if isForeignKeyViolation(err) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, err
	}
	return p.GetIELTSSectionByID(ctx, id)
}

func nullID(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

func (p *Postgres) DeleteIELTSSection(ctx context.Context, id int64) error {
	return p.execOne(ctx, `DELETE FROM ielts_sections WHERE id = $1`, id)
}

// ListPublishedIELTSSections returns live sections of one skill (or all, when
// skill is empty) in published books, with where each one is.
func (p *Postgres) ListPublishedIELTSSections(ctx context.Context, skill string) ([]IELTSSection, error) {
	rows, err := p.pool.Query(ctx, `SELECT s.id, s.test_id, s.skill, s.part, s.data, s.published, '', s.updated_at,
			t.id, b.id, b.kind, b.number, b.title, b.year, t.number, t.title, b.published
		FROM ielts_sections s JOIN ielts_tests t ON t.id = s.test_id JOIN ielts_books b ON b.id = t.book_id
		WHERE s.published AND b.published AND ($1 = '' OR s.skill = $1)
		ORDER BY b.kind, b.number DESC, t.number, s.skill, s.part`, skill)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IELTSSection
	for rows.Next() {
		var i IELTSTestInfo
		s, err := scanSection(rows, &i.TestID, &i.BookID, &i.Kind, &i.BookNumber, &i.BookTitle, &i.Year, &i.TestNumber, &i.Title, &i.Published)
		if err != nil {
			return nil, err
		}
		s.Test = &i
		out = append(out, s)
	}
	return out, rows.Err()
}

// ---- Student progress ----

func (p *Postgres) GetIELTSAnswers(ctx context.Context, studentID, testID int64) (map[string]map[string]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT skill, answers FROM ielts_answers WHERE student_id = $1 AND test_id = $2`, studentID, testID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]string{}
	for rows.Next() {
		var (
			skill string
			raw   []byte
			m     map[string]string
		)
		if err := rows.Scan(&skill, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, err
		}
		out[skill] = m
	}
	return out, rows.Err()
}

func (p *Postgres) SaveIELTSAnswers(ctx context.Context, studentID, testID int64, skill string, answers map[string]string) error {
	raw, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx, `INSERT INTO ielts_answers (student_id, test_id, skill, answers) VALUES ($1,$2,$3,$4)
		ON CONFLICT (student_id, test_id, skill) DO UPDATE SET answers = EXCLUDED.answers, updated_at = now()`, studentID, testID, skill, raw)
	if isForeignKeyViolation(err) {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) GetIELTSNotes(ctx context.Context, studentID, sectionID int64) (json.RawMessage, error) {
	var raw []byte
	err := p.pool.QueryRow(ctx, `SELECT notes FROM ielts_notes WHERE student_id = $1 AND section_id = $2`, studentID, sectionID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return json.RawMessage("[]"), nil
	}
	return raw, err
}

func (p *Postgres) SaveIELTSNotes(ctx context.Context, studentID, sectionID int64, notes json.RawMessage) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO ielts_notes (student_id, section_id, notes) VALUES ($1,$2,$3)
		ON CONFLICT (student_id, section_id) DO UPDATE SET notes = EXCLUDED.notes, updated_at = now()`, studentID, sectionID, []byte(notes))
	return err
}

func (p *Postgres) GetIELTSDraft(ctx context.Context, studentID, sectionID int64) (string, error) {
	var body string
	err := p.pool.QueryRow(ctx, `SELECT body FROM ielts_drafts WHERE student_id = $1 AND section_id = $2`, studentID, sectionID).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return body, err
}

func (p *Postgres) SaveIELTSDraft(ctx context.Context, studentID, sectionID int64, body string) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO ielts_drafts (student_id, section_id, body) VALUES ($1,$2,$3)
		ON CONFLICT (student_id, section_id) DO UPDATE SET body = EXCLUDED.body, updated_at = now()`, studentID, sectionID, body)
	return err
}

// ---- Feedback ----

const feedbackCols = `id, section_id, kind, input, status, result, band::float8, error, created_at, finished_at`

func scanFeedback(row pgx.Row) (IELTSFeedback, error) {
	var (
		f           IELTSFeedback
		input, resl []byte
	)
	err := row.Scan(&f.ID, &f.SectionID, &f.Kind, &input, &f.Status, &resl, &f.Band, &f.Error, &f.CreatedAt, &f.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, ErrNotFound
	}
	f.Input = input
	if resl != nil {
		f.Result = resl
	}
	return f, err
}

func (p *Postgres) CreateIELTSFeedback(ctx context.Context, studentID, sectionID int64, kind string, input json.RawMessage) (IELTSFeedback, error) {
	return scanFeedback(p.pool.QueryRow(ctx, `INSERT INTO ielts_feedback (student_id, section_id, kind, input) VALUES ($1,$2,$3,$4)
		RETURNING `+feedbackCols, studentID, sectionID, kind, []byte(input)))
}

func (p *Postgres) FinishIELTSFeedback(ctx context.Context, id int64, result json.RawMessage, band *float64, status, errText string) error {
	var res []byte
	if result != nil {
		res = result
	}
	_, err := p.pool.Exec(ctx, `UPDATE ielts_feedback SET result = $2, band = $3, status = $4, error = $5, finished_at = now() WHERE id = $1`,
		id, res, band, status, errText)
	return err
}

func (p *Postgres) GetIELTSFeedback(ctx context.Context, id, studentID int64) (IELTSFeedback, error) {
	return scanFeedback(p.pool.QueryRow(ctx, `SELECT `+feedbackCols+` FROM ielts_feedback WHERE id = $1 AND student_id = $2`, id, studentID))
}

func (p *Postgres) ListIELTSFeedback(ctx context.Context, studentID, sectionID int64, limit int) ([]IELTSFeedback, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+feedbackCols+` FROM ielts_feedback WHERE student_id = $1 AND section_id = $2
		ORDER BY created_at DESC LIMIT $3`, studentID, sectionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IELTSFeedback{}
	for rows.Next() {
		f, err := scanFeedback(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// LatestIELTSFeedbackForTest returns the newest finished feedback for each
// writing task and speaking part of a test, keyed by section id.
func (p *Postgres) LatestIELTSFeedbackForTest(ctx context.Context, studentID, testID int64) (map[int64]IELTSFeedback, error) {
	rows, err := p.pool.Query(ctx, `SELECT DISTINCT ON (f.section_id) `+prefixCols("f.", feedbackCols)+`
		FROM ielts_feedback f JOIN ielts_sections s ON s.id = f.section_id
		WHERE f.student_id = $1 AND s.test_id = $2 AND f.status = 'done'
		ORDER BY f.section_id, f.created_at DESC`, studentID, testID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]IELTSFeedback{}
	for rows.Next() {
		f, err := scanFeedback(rows)
		if err != nil {
			return nil, err
		}
		out[f.SectionID] = f
	}
	return out, rows.Err()
}

func (p *Postgres) CountIELTSFeedbackSince(ctx context.Context, studentID int64, kind string, since time.Time) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM ielts_feedback WHERE student_id = $1 AND kind = $2 AND created_at >= $3 AND status <> 'failed'`,
		studentID, kind, since).Scan(&n)
	return n, err
}

// ---- Vocabulary and bookmarks ----

func (p *Postgres) ListIELTSStarred(ctx context.Context, studentID int64) ([]IELTSStarred, error) {
	rows, err := p.pool.Query(ctx, `SELECT w.word, w.definition, w.context, w.section_id, w.starred_at,
			COALESCE(b.kind, ''), COALESCE(b.number, 0), COALESCE(t.number, 0), COALESCE(s.skill, ''), COALESCE(s.part, 0)
		FROM ielts_starred w
		LEFT JOIN ielts_sections s ON s.id = w.section_id
		LEFT JOIN ielts_tests t ON t.id = s.test_id
		LEFT JOIN ielts_books b ON b.id = t.book_id
		WHERE w.student_id = $1 ORDER BY w.starred_at DESC`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IELTSStarred{}
	for rows.Next() {
		var (
			w                IELTSStarred
			kind, skill      string
			book, test, part int
		)
		if err := rows.Scan(&w.Word, &w.Definition, &w.Context, &w.SectionID, &w.StarredAt, &kind, &book, &test, &skill, &part); err != nil {
			return nil, err
		}
		if kind != "" {
			w.Source, w.SourceName = IELTSSectionPath(kind, book, test, skill, part), IELTSSectionName(kind, book, test, skill, part)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (p *Postgres) StarIELTSWord(ctx context.Context, studentID int64, s IELTSStarred) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO ielts_starred (student_id, word, definition, context, section_id) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (student_id, word) DO UPDATE SET definition = EXCLUDED.definition, context = EXCLUDED.context,
			section_id = EXCLUDED.section_id, starred_at = now()`, studentID, s.Word, s.Definition, s.Context, s.SectionID)
	if isForeignKeyViolation(err) {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) UnstarIELTSWord(ctx context.Context, studentID int64, word string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM ielts_starred WHERE student_id = $1 AND word = $2`, studentID, word)
	return err
}

func (p *Postgres) GetIELTSDictionary(ctx context.Context, word string) (json.RawMessage, error) {
	var raw []byte
	err := p.pool.QueryRow(ctx, `SELECT data FROM ielts_dictionary WHERE word = $1 AND fetched_at > now() - interval '180 days'`, word).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return raw, err
}

func (p *Postgres) SaveIELTSDictionary(ctx context.Context, word string, data json.RawMessage) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO ielts_dictionary (word, data) VALUES ($1,$2)
		ON CONFLICT (word) DO UPDATE SET data = EXCLUDED.data, fetched_at = now()`, word, []byte(data))
	return err
}

func (p *Postgres) GetIELTSLast(ctx context.Context, studentID int64) (*IELTSLast, error) {
	var l IELTSLast
	err := p.pool.QueryRow(ctx, `SELECT path, label, updated_at FROM ielts_last WHERE student_id = $1`, studentID).Scan(&l.Path, &l.Label, &l.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &l, err
}

func (p *Postgres) SaveIELTSLast(ctx context.Context, studentID int64, path, label string) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO ielts_last (student_id, path, label) VALUES ($1,$2,$3)
		ON CONFLICT (student_id) DO UPDATE SET path = EXCLUDED.path, label = EXCLUDED.label, updated_at = now()`, studentID, path, label)
	return err
}

func (p *Postgres) ListIELTSAttempts(ctx context.Context, studentID int64) ([]IELTSAttempt, error) {
	rows, err := p.pool.Query(ctx, `SELECT t.id, b.id, b.kind, b.number, b.title, b.year, t.number, t.title, b.published, x.updated
		FROM (SELECT test_id, max(updated_at) AS updated FROM (
				SELECT test_id, updated_at FROM ielts_answers WHERE student_id = $1
				UNION ALL
				SELECT s.test_id, f.created_at FROM ielts_feedback f JOIN ielts_sections s ON s.id = f.section_id WHERE f.student_id = $1
			) a GROUP BY test_id) x
		JOIN ielts_tests t ON t.id = x.test_id JOIN ielts_books b ON b.id = t.book_id
		ORDER BY x.updated DESC LIMIT 50`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IELTSAttempt{}
	for rows.Next() {
		var a IELTSAttempt
		if err := rows.Scan(&a.TestID, &a.BookID, &a.Kind, &a.BookNumber, &a.BookTitle, &a.Year, &a.TestNumber, &a.Title, &a.Published, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// IELTSSectionPath is the website address of a section.
func IELTSSectionPath(kind string, book, test int, skill string, part int) string {
	k := "academic"
	if kind == "general" {
		k = "general-training"
	}
	return "/ielts/practice/" + k + "/" + itoa(book) + "/" + itoa(test) + "/" + skill + "/" + itoa(part)
}

// IELTSSectionName is e.g. "Academic 1 Test 2 Reading 3".
func IELTSSectionName(kind string, book, test int, skill string, part int) string {
	k := "Academic"
	if kind == "general" {
		k = "General Training"
	}
	return k + " " + itoa(book) + " Test " + itoa(test) + " " + string(skill[0]-32) + skill[1:] + " " + itoa(part)
}

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func isUniqueViolation(err error) bool     { return pgCode(err) == "23505" }
func isForeignKeyViolation(err error) bool { return pgCode(err) == "23503" }

type pgconnTag = pgconn.CommandTag

func (p *Postgres) execOne(ctx context.Context, sql string, args ...any) error {
	tag, err := p.pool.Exec(ctx, sql, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func itoa(n int) string { return strconv.Itoa(n) }
