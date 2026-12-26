package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ---------- Types ----------

// StudentAccount is a student who signed in to the portal with Google.
type StudentAccount struct {
	ID          int64      `json:"id"`
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	Picture     string     `json:"picture"`
	Phone       string     `json:"phone"`
	Destination string     `json:"destination"`
	StudyLevel  string     `json:"studyLevel"`
	Course      string     `json:"course"`
	University  string     `json:"university"`
	Intake      string     `json:"intake"`
	CreatedAt   time.Time  `json:"createdAt"`
	LastLoginAt *time.Time `json:"lastLoginAt"`
	// How the student signs in, and whether the email address is confirmed.
	HasGoogle     bool `json:"hasGoogle"`
	HasPassword   bool `json:"hasPassword"`
	EmailVerified bool `json:"emailVerified"`
	// ImpersonatedBy names the admin when an admin has signed in as this student.
	ImpersonatedBy string `json:"impersonatedBy,omitempty"`
}

// StudentSummary adds practice statistics for the admin list.
type StudentSummary struct {
	StudentAccount
	Sessions     int        `json:"sessions"`
	AverageScore *float64   `json:"averageScore"`
	LastPractice *time.Time `json:"lastPractice"`
}

// Question is one interview practice question.
type Question struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	Category  string    `json:"category"`
	Question  string    `json:"question"`
	Guidance  string    `json:"guidance"`
	Active    bool      `json:"active"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// PracticeQuestion is a question as asked in one session.
type PracticeQuestion struct {
	ID       int64  `json:"id"`
	Category string `json:"category"`
	Question string `json:"question"`
	Guidance string `json:"-"`
}

// PracticeAnswer is the student's answer to one question.
type PracticeAnswer struct {
	QuestionID int64  `json:"questionId"`
	Answer     string `json:"answer"`
	Seconds    int    `json:"seconds"`
}

// PracticeSession is one interview practice run.
type PracticeSession struct {
	ID         int64              `json:"id"`
	StudentID  int64              `json:"studentId"`
	Kind       string             `json:"kind"`
	Category   string             `json:"category"`
	Status     string             `json:"status"`
	Questions  []PracticeQuestion `json:"questions"`
	Answers    []PracticeAnswer   `json:"answers"`
	Result     json.RawMessage    `json:"result"`
	Overall    *float64           `json:"overall"`
	Error      string             `json:"error,omitempty"`
	CreatedAt  time.Time          `json:"createdAt"`
	FinishedAt *time.Time         `json:"finishedAt"`
}

// ChatMessage is one message in an AI counsellor conversation.
type ChatMessage struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"createdAt"`
}

// ChatConversation is a conversation with the AI counsellor.
type ChatConversation struct {
	ID           string        `json:"id"`
	StudentName  string        `json:"studentName"`
	StudentEmail string        `json:"studentEmail"`
	MessageCount int           `json:"messageCount"`
	Preview      string        `json:"preview"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
	Messages     []ChatMessage `json:"messages,omitempty"`
}

// AIUsage totals AI calls for one feature.
type AIUsage struct {
	Feature      string `json:"feature"`
	Calls        int    `json:"calls"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
}

// Guide is a dated, sourced article.
type Guide struct {
	Slug       string    `json:"slug"`
	Title      string    `json:"title"`
	Summary    string    `json:"summary"`
	Topic      string    `json:"topic"`
	Body       string    `json:"body"`
	Sources    string    `json:"sources"`
	VerifiedOn *string   `json:"verifiedOn"` // YYYY-MM-DD
	ChangeNote string    `json:"changeNote"`
	Published  bool      `json:"published"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// ErrSessionClosed means a practice session can no longer be changed.
var ErrSessionClosed = errors.New("session is no longer in progress")

// PortalStore covers student accounts, practice, the AI counsellor and guides.
type PortalStore interface {
	GetJSONSetting(ctx context.Context, key string, dst any) (*time.Time, error)
	SaveJSONSetting(ctx context.Context, key string, v any, userID int64) error

	UpsertStudentGoogle(ctx context.Context, email, sub, name, picture string) (StudentAccount, error)
	CreateStudentPassword(ctx context.Context, email, name, phone, hash string) (StudentAccount, error)
	StudentByEmail(ctx context.Context, email string) (StudentAccount, string, error)
	CreateStudentToken(ctx context.Context, tokenHash []byte, studentID int64, purpose string, expires time.Time) error
	UseStudentToken(ctx context.Context, tokenHash []byte, purpose string) (int64, error)
	ConfirmStudentEmail(ctx context.Context, id int64) (StudentAccount, error)
	SetStudentPassword(ctx context.Context, id int64, hash string) (StudentAccount, error)
	SetStudentPhone(ctx context.Context, id int64, phone string) (StudentAccount, error)
	GetStudentAccount(ctx context.Context, id int64) (StudentAccount, error)
	UpdateStudentProfile(ctx context.Context, a StudentAccount) (StudentAccount, error)
	DeleteStudentAccount(ctx context.Context, id int64) error
	ListStudentAccounts(ctx context.Context, query string, limit, offset int) ([]StudentSummary, int, error)
	CreateStudentSession(ctx context.Context, tokenHash []byte, studentID int64, expires time.Time) error
	StudentSessionAccount(ctx context.Context, tokenHash []byte) (StudentAccount, error)
	DeleteStudentSession(ctx context.Context, tokenHash []byte) error
	CreateImpersonationSession(ctx context.Context, tokenHash []byte, student StudentAccount, admin User, ip string, expires time.Time) error
	ListImpersonations(ctx context.Context, studentID int64, limit int) ([]Impersonation, error)
	EnquiriesByEmail(ctx context.Context, email string) ([]Enquiry, error)

	ListChecklist(ctx context.Context, studentID int64) (map[string][]string, error)
	SetChecklistItem(ctx context.Context, studentID int64, list, item string, done bool) error

	ListQuestions(ctx context.Context, kind string, includeInactive bool) ([]Question, error)
	CreateQuestion(ctx context.Context, q Question) (Question, error)
	UpdateQuestion(ctx context.Context, q Question) (Question, error)
	DeleteQuestion(ctx context.Context, id int64) error
	RandomQuestions(ctx context.Context, kind, category string, n int) ([]PracticeQuestion, error)

	CreatePractice(ctx context.Context, p PracticeSession) (PracticeSession, error)
	GetPractice(ctx context.Context, id, studentID int64) (PracticeSession, error)
	SavePracticeAnswers(ctx context.Context, id, studentID int64, answers []PracticeAnswer) error
	StartScoring(ctx context.Context, id, studentID int64) (PracticeSession, error)
	FinishPractice(ctx context.Context, id int64, result json.RawMessage, overall *float64, status, errText string) error
	ListPractice(ctx context.Context, studentID int64, limit int) ([]PracticeSession, error)
	CountPracticeSince(ctx context.Context, studentID int64, since time.Time) (int, error)

	TouchConversation(ctx context.Context, id, visitor string, studentID *int64) error
	AddChatMessage(ctx context.Context, conversationID, role, content string, in, out int) error
	ChatHistory(ctx context.Context, conversationID string) ([]ChatMessage, error)
	CountVisitorMessagesSince(ctx context.Context, visitor string, since time.Time) (int, error)
	ListConversations(ctx context.Context, limit, offset int) ([]ChatConversation, int, error)
	GetConversation(ctx context.Context, id string) (ChatConversation, error)

	RecordAIUsage(ctx context.Context, feature string, in, out int) error
	AIUsageSince(ctx context.Context, since time.Time) ([]AIUsage, error)

	ListGuides(ctx context.Context, publishedOnly bool) ([]Guide, error)
	GetGuide(ctx context.Context, slug string) (Guide, error)
	CreateGuide(ctx context.Context, g Guide) (Guide, error)
	UpdateGuide(ctx context.Context, g Guide) (Guide, error)
	DeleteGuide(ctx context.Context, slug string) error
}

// ---------- Settings ----------

// GetJSONSetting decodes the stored value for key over dst (which should hold
// the defaults). It returns when it was saved, or nil if it never was.
func (p *Postgres) GetJSONSetting(ctx context.Context, key string, dst any) (*time.Time, error) {
	var raw []byte
	var updated time.Time
	err := p.pool.QueryRow(ctx, `SELECT value, updated_at FROM site_settings WHERE key = $1`, key).Scan(&raw, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return nil, err
	}
	return &updated, nil
}

func (p *Postgres) SaveJSONSetting(ctx context.Context, key string, v any, userID int64) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx, `
		INSERT INTO site_settings (key, value, updated_at, updated_by) VALUES ($1, $2, now(), NULLIF($3, 0))
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now(), updated_by = EXCLUDED.updated_by`,
		key, raw, userID)
	return err
}

// ---------- Student accounts ----------

const accountCols = `id, email, name, picture, phone, destination, study_level, course, university, intake, created_at, last_login_at, google_sub IS NOT NULL, password_hash <> '', email_verified_at IS NOT NULL`

func scanAccount(row pgx.Row, extra ...any) (StudentAccount, error) {
	var a StudentAccount
	err := row.Scan(append([]any{&a.ID, &a.Email, &a.Name, &a.Picture, &a.Phone, &a.Destination, &a.StudyLevel, &a.Course,
		&a.University, &a.Intake, &a.CreatedAt, &a.LastLoginAt, &a.HasGoogle, &a.HasPassword, &a.EmailVerified}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// UpsertStudentGoogle finds the student by Google account, or creates one.
// An email already used by a different Google account is refused.
func (p *Postgres) UpsertStudentGoogle(ctx context.Context, email, sub, name, picture string) (StudentAccount, error) {
	a, err := scanAccount(p.pool.QueryRow(ctx, `
		UPDATE student_accounts SET email = $2, picture = $3, name = CASE WHEN name = '' THEN $4 ELSE name END
		WHERE google_sub = $1 RETURNING `+accountCols, sub, email, picture, name))
	if err == nil || !errors.Is(err, ErrNotFound) {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return a, ErrGoogleMismatch
		}
		return a, err
	}
	// An account made with email and password: link it. Google has confirmed the
	// address, so if it was never confirmed the password may not be the owner's:
	// drop it.
	a, err = scanAccount(p.pool.QueryRow(ctx, `
		UPDATE student_accounts SET google_sub = $2, picture = $3, name = CASE WHEN name = '' THEN $4 ELSE name END,
			password_hash = CASE WHEN email_verified_at IS NULL THEN '' ELSE password_hash END,
			email_verified_at = coalesce(email_verified_at, now())
		WHERE email = $1 AND google_sub IS NULL RETURNING `+accountCols, email, sub, picture, name))
	if !errors.Is(err, ErrNotFound) {
		return a, err
	}
	a, err = scanAccount(p.pool.QueryRow(ctx, `
		INSERT INTO student_accounts (email, google_sub, name, picture, email_verified_at) VALUES ($1, $2, $3, $4, now())
		RETURNING `+accountCols, email, sub, name, picture))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return a, ErrGoogleMismatch
	}
	return a, err
}

// CreateStudentPassword starts an email-and-password account, unconfirmed.
// Signing up again before confirming replaces the details. ErrConflict means
// the address already has a confirmed or Google account.
func (p *Postgres) CreateStudentPassword(ctx context.Context, email, name, phone, hash string) (StudentAccount, error) {
	a, err := scanAccount(p.pool.QueryRow(ctx, `
		INSERT INTO student_accounts (email, name, phone, password_hash) VALUES ($1, $2, $3, $4)
		ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name, phone = EXCLUDED.phone, password_hash = EXCLUDED.password_hash
			WHERE student_accounts.email_verified_at IS NULL AND student_accounts.google_sub IS NULL
		RETURNING `+accountCols, email, name, phone, hash))
	if errors.Is(err, ErrNotFound) {
		return a, ErrConflict
	}
	return a, err
}

// StudentByEmail returns the account and its password hash ("" if none).
func (p *Postgres) StudentByEmail(ctx context.Context, email string) (StudentAccount, string, error) {
	var hash string
	row := p.pool.QueryRow(ctx, `SELECT `+accountCols+`, password_hash FROM student_accounts WHERE email = $1`, email)
	var a StudentAccount
	err := row.Scan(&a.ID, &a.Email, &a.Name, &a.Picture, &a.Phone, &a.Destination, &a.StudyLevel, &a.Course,
		&a.University, &a.Intake, &a.CreatedAt, &a.LastLoginAt, &a.HasGoogle, &a.HasPassword, &a.EmailVerified, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, "", ErrNotFound
	}
	return a, hash, err
}

// CreateStudentToken stores a one-time link, replacing older ones for the same purpose.
func (p *Postgres) CreateStudentToken(ctx context.Context, tokenHash []byte, studentID int64, purpose string, expires time.Time) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM student_tokens WHERE (student_id = $1 AND purpose = $2) OR expires_at < now()`, studentID, purpose); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO student_tokens (token_hash, student_id, purpose, expires_at) VALUES ($1, $2, $3, $4)`,
		tokenHash, studentID, purpose, expires); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UseStudentToken consumes a one-time link and returns its student.
func (p *Postgres) UseStudentToken(ctx context.Context, tokenHash []byte, purpose string) (int64, error) {
	var id int64
	err := p.pool.QueryRow(ctx, `DELETE FROM student_tokens WHERE token_hash = $1 AND purpose = $2 AND expires_at > now()
		RETURNING student_id`, tokenHash, purpose).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// ConfirmStudentEmail marks the address confirmed.
func (p *Postgres) ConfirmStudentEmail(ctx context.Context, id int64) (StudentAccount, error) {
	return scanAccount(p.pool.QueryRow(ctx, `UPDATE student_accounts SET email_verified_at = coalesce(email_verified_at, now())
		WHERE id = $1 RETURNING `+accountCols, id))
}

// SetStudentPassword sets a new password after a reset link, which also
// confirms the address, and signs the student out everywhere.
func (p *Postgres) SetStudentPassword(ctx context.Context, id int64, hash string) (StudentAccount, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return StudentAccount{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM student_sessions WHERE student_id = $1`, id); err != nil {
		return StudentAccount{}, err
	}
	a, err := scanAccount(tx.QueryRow(ctx, `UPDATE student_accounts SET password_hash = $2,
		email_verified_at = coalesce(email_verified_at, now()) WHERE id = $1 RETURNING `+accountCols, id, hash))
	if err != nil {
		return a, err
	}
	return a, tx.Commit(ctx)
}

// SetStudentPhone saves a mobile number (already normalised).
func (p *Postgres) SetStudentPhone(ctx context.Context, id int64, phone string) (StudentAccount, error) {
	return scanAccount(p.pool.QueryRow(ctx, `UPDATE student_accounts SET phone = $2,
		phone_verified_at = CASE WHEN phone = $2 THEN phone_verified_at END WHERE id = $1 RETURNING `+accountCols, id, phone))
}

func (p *Postgres) GetStudentAccount(ctx context.Context, id int64) (StudentAccount, error) {
	return scanAccount(p.pool.QueryRow(ctx, `SELECT `+accountCols+` FROM student_accounts WHERE id = $1`, id))
}

func (p *Postgres) UpdateStudentProfile(ctx context.Context, a StudentAccount) (StudentAccount, error) {
	return scanAccount(p.pool.QueryRow(ctx, `
		UPDATE student_accounts SET name = $2, phone = $3, destination = $4, study_level = $5, course = $6,
			university = $7, intake = $8, phone_verified_at = CASE WHEN phone = $3 THEN phone_verified_at END
		WHERE id = $1 RETURNING `+accountCols,
		a.ID, a.Name, a.Phone, a.Destination, a.StudyLevel, a.Course, a.University, a.Intake))
}

func (p *Postgres) DeleteStudentAccount(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM student_accounts WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) ListStudentAccounts(ctx context.Context, query string, limit, offset int) ([]StudentSummary, int, error) {
	where, args := "", []any{}
	if q := strings.TrimSpace(query); q != "" {
		args = append(args, "%"+strings.ToLower(q)+"%")
		where = `WHERE lower(a.name) LIKE $1 OR lower(a.email) LIKE $1 OR a.phone LIKE $1 OR lower(a.course) LIKE $1 OR lower(a.university) LIKE $1`
	}
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM student_accounts a `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := p.pool.Query(ctx, fmt.Sprintf(`
		SELECT a.id, a.email, a.name, a.picture, a.phone, a.destination, a.study_level, a.course, a.university,
			a.intake, a.created_at, a.last_login_at, a.google_sub IS NOT NULL, a.password_hash <> '', a.email_verified_at IS NOT NULL,
			count(s.id) FILTER (WHERE s.status = 'scored'), avg(s.overall)::float8, max(s.created_at)
		FROM student_accounts a LEFT JOIN practice_sessions s ON s.student_id = a.id
		%s GROUP BY a.id ORDER BY coalesce(a.last_login_at, a.created_at) DESC LIMIT $%d OFFSET $%d`,
		where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []StudentSummary{}
	for rows.Next() {
		var s StudentSummary
		a := &s.StudentAccount
		if err := rows.Scan(&a.ID, &a.Email, &a.Name, &a.Picture, &a.Phone, &a.Destination, &a.StudyLevel, &a.Course,
			&a.University, &a.Intake, &a.CreatedAt, &a.LastLoginAt, &a.HasGoogle, &a.HasPassword, &a.EmailVerified, &s.Sessions, &s.AverageScore, &s.LastPractice); err != nil {
			return nil, 0, err
		}
		out = append(out, s)
	}
	return out, total, rows.Err()
}

func (p *Postgres) CreateStudentSession(ctx context.Context, tokenHash []byte, studentID int64, expires time.Time) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM student_sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO student_sessions (token_hash, student_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, studentID, expires); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE student_accounts SET last_login_at = now() WHERE id = $1`, studentID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) StudentSessionAccount(ctx context.Context, tokenHash []byte) (StudentAccount, error) {
	var by string
	a, err := scanAccount(p.pool.QueryRow(ctx, `
		SELECT `+prefixCols("a.", accountCols)+`, COALESCE(NULLIF(u.name, ''), u.email, '')
		FROM student_sessions s JOIN student_accounts a ON a.id = s.student_id
		LEFT JOIN admin_users u ON u.id = s.impersonated_by
		WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash), &by)
	a.ImpersonatedBy = by
	return a, err
}

// Impersonation is one time an admin signed in as a student.
type Impersonation struct {
	AdminEmail string    `json:"adminEmail"`
	IP         string    `json:"ip"`
	StartedAt  time.Time `json:"startedAt"`
}

// CreateImpersonationSession signs an admin in as a student, without touching
// the student's own sessions or last sign-in time, and logs it.
func (p *Postgres) CreateImpersonationSession(ctx context.Context, tokenHash []byte, student StudentAccount, admin User, ip string, expires time.Time) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `INSERT INTO student_sessions (token_hash, student_id, expires_at, impersonated_by) VALUES ($1, $2, $3, $4)`,
		tokenHash, student.ID, expires, admin.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO impersonation_log (admin_id, admin_email, student_id, student_email, ip) VALUES ($1, $2, $3, $4, $5)`,
		admin.ID, admin.Email, student.ID, student.Email, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) ListImpersonations(ctx context.Context, studentID int64, limit int) ([]Impersonation, error) {
	rows, err := p.pool.Query(ctx, `SELECT admin_email, ip, started_at FROM impersonation_log
		WHERE student_id = $1 ORDER BY started_at DESC LIMIT $2`, studentID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Impersonation, error) {
		var i Impersonation
		return i, r.Scan(&i.AdminEmail, &i.IP, &i.StartedAt)
	})
}

func (p *Postgres) DeleteStudentSession(ctx context.Context, tokenHash []byte) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM student_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (p *Postgres) EnquiriesByEmail(ctx context.Context, email string) ([]Enquiry, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+enquiryCols+` FROM enquiries WHERE lower(email) = lower($1)
		ORDER BY created_at DESC LIMIT 50`, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Enquiry{}
	for rows.Next() {
		e, err := scanEnquiry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func prefixCols(prefix, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = prefix + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}

// ---------- Checklist ----------

func (p *Postgres) ListChecklist(ctx context.Context, studentID int64) (map[string][]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT list, item FROM checklist_progress WHERE student_id = $1 ORDER BY done_at`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var l, i string
		if err := rows.Scan(&l, &i); err != nil {
			return nil, err
		}
		out[l] = append(out[l], i)
	}
	return out, rows.Err()
}

func (p *Postgres) SetChecklistItem(ctx context.Context, studentID int64, list, item string, done bool) error {
	var err error
	if done {
		_, err = p.pool.Exec(ctx, `INSERT INTO checklist_progress (student_id, list, item) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, studentID, list, item)
	} else {
		_, err = p.pool.Exec(ctx, `DELETE FROM checklist_progress WHERE student_id = $1 AND list = $2 AND item = $3`,
			studentID, list, item)
	}
	return err
}

// ---------- Question bank ----------

const questionCols = `id, kind, category, question, guidance, active, updated_at`

func scanQuestion(row pgx.Row) (Question, error) {
	var q Question
	err := row.Scan(&q.ID, &q.Kind, &q.Category, &q.Question, &q.Guidance, &q.Active, &q.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return q, ErrNotFound
	}
	return q, err
}

func (p *Postgres) ListQuestions(ctx context.Context, kind string, includeInactive bool) ([]Question, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+questionCols+` FROM interview_questions
		WHERE ($1 = '' OR kind = $1) AND ($2 OR active) ORDER BY kind, category, id`, kind, includeInactive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Question{}
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (p *Postgres) CreateQuestion(ctx context.Context, q Question) (Question, error) {
	return scanQuestion(p.pool.QueryRow(ctx, `INSERT INTO interview_questions (kind, category, question, guidance, active)
		VALUES ($1, $2, $3, $4, $5) RETURNING `+questionCols, q.Kind, q.Category, q.Question, q.Guidance, q.Active))
}

func (p *Postgres) UpdateQuestion(ctx context.Context, q Question) (Question, error) {
	return scanQuestion(p.pool.QueryRow(ctx, `UPDATE interview_questions SET kind = $2, category = $3, question = $4,
		guidance = $5, active = $6, updated_at = now() WHERE id = $1 RETURNING `+questionCols,
		q.ID, q.Kind, q.Category, q.Question, q.Guidance, q.Active))
}

func (p *Postgres) DeleteQuestion(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM interview_questions WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// RandomQuestions picks n active questions. With no category it spreads the
// picks across categories so a full mock covers every topic.
func (p *Postgres) RandomQuestions(ctx context.Context, kind, category string, n int) ([]PracticeQuestion, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, category, question, guidance FROM (
			SELECT *, row_number() OVER (PARTITION BY category ORDER BY random()) AS rn
			FROM interview_questions WHERE active AND kind = $1 AND ($2 = '' OR category = $2)
		) q ORDER BY rn, random() LIMIT $3`, kind, category, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PracticeQuestion{}
	for rows.Next() {
		var q PracticeQuestion
		if err := rows.Scan(&q.ID, &q.Category, &q.Question, &q.Guidance); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// ---------- Practice sessions ----------

// practiceQuestionRow keeps guidance in the database (hidden from students in JSON).
type practiceQuestionRow struct {
	ID       int64  `json:"id"`
	Category string `json:"category"`
	Question string `json:"question"`
	Guidance string `json:"guidance"`
}

const practiceCols = `id, student_id, kind, category, status, questions, answers, result, overall::float8, error, created_at, finished_at`

func scanPractice(row pgx.Row) (PracticeSession, error) {
	var s PracticeSession
	var qs, ans []byte
	var result []byte
	err := row.Scan(&s.ID, &s.StudentID, &s.Kind, &s.Category, &s.Status, &qs, &ans, &result, &s.Overall, &s.Error,
		&s.CreatedAt, &s.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, err
	}
	var rowsQ []practiceQuestionRow
	if err := json.Unmarshal(qs, &rowsQ); err != nil {
		return s, err
	}
	for _, q := range rowsQ {
		s.Questions = append(s.Questions, PracticeQuestion(q))
	}
	if err := json.Unmarshal(ans, &s.Answers); err != nil {
		return s, err
	}
	if len(result) > 0 {
		s.Result = result
	}
	return s, nil
}

func (p *Postgres) CreatePractice(ctx context.Context, s PracticeSession) (PracticeSession, error) {
	rowsQ := make([]practiceQuestionRow, len(s.Questions))
	for i, q := range s.Questions {
		rowsQ[i] = practiceQuestionRow(q)
	}
	qs, _ := json.Marshal(rowsQ)
	return scanPractice(p.pool.QueryRow(ctx, `INSERT INTO practice_sessions (student_id, kind, category, questions)
		VALUES ($1, $2, $3, $4) RETURNING `+practiceCols, s.StudentID, s.Kind, s.Category, qs))
}

// GetPractice loads a session; studentID 0 means any student (admin).
func (p *Postgres) GetPractice(ctx context.Context, id, studentID int64) (PracticeSession, error) {
	return scanPractice(p.pool.QueryRow(ctx, `SELECT `+practiceCols+` FROM practice_sessions
		WHERE id = $1 AND ($2 = 0 OR student_id = $2)`, id, studentID))
}

func (p *Postgres) SavePracticeAnswers(ctx context.Context, id, studentID int64, answers []PracticeAnswer) error {
	raw, _ := json.Marshal(answers)
	tag, err := p.pool.Exec(ctx, `UPDATE practice_sessions SET answers = $3
		WHERE id = $1 AND student_id = $2 AND status = 'in_progress'`, id, studentID, raw)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSessionClosed
	}
	return err
}

// StartScoring moves an in-progress (or failed) session to "scoring".
func (p *Postgres) StartScoring(ctx context.Context, id, studentID int64) (PracticeSession, error) {
	s, err := scanPractice(p.pool.QueryRow(ctx, `UPDATE practice_sessions SET status = 'scoring', error = ''
		WHERE id = $1 AND student_id = $2 AND status IN ('in_progress', 'failed') RETURNING `+practiceCols, id, studentID))
	if errors.Is(err, ErrNotFound) {
		return s, ErrSessionClosed
	}
	return s, err
}

func (p *Postgres) FinishPractice(ctx context.Context, id int64, result json.RawMessage, overall *float64, status, errText string) error {
	var res any
	if len(result) > 0 {
		res = []byte(result)
	}
	_, err := p.pool.Exec(ctx, `UPDATE practice_sessions SET result = $2, overall = $3, status = $4, error = $5,
		finished_at = now() WHERE id = $1`, id, res, overall, status, errText)
	return err
}

func (p *Postgres) ListPractice(ctx context.Context, studentID int64, limit int) ([]PracticeSession, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+practiceCols+` FROM practice_sessions WHERE student_id = $1
		ORDER BY created_at DESC LIMIT $2`, studentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PracticeSession{}
	for rows.Next() {
		s, err := scanPractice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *Postgres) CountPracticeSince(ctx context.Context, studentID int64, since time.Time) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM practice_sessions WHERE student_id = $1 AND created_at >= $2
		AND status IN ('scoring', 'scored')`, studentID, since).Scan(&n)
	return n, err
}

// ---------- AI counsellor ----------

func (p *Postgres) TouchConversation(ctx context.Context, id, visitor string, studentID *int64) error {
	_, err := p.pool.Exec(ctx, `
		INSERT INTO chat_conversations (id, visitor, student_id) VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET updated_at = now(),
			student_id = COALESCE(chat_conversations.student_id, EXCLUDED.student_id)`, id, visitor, studentID)
	return err
}

func (p *Postgres) AddChatMessage(ctx context.Context, conversationID, role, content string, in, out int) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `INSERT INTO chat_messages (conversation_id, role, content, input_tokens, output_tokens)
		VALUES ($1, $2, $3, $4, $5)`, conversationID, role, content, in, out); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE chat_conversations SET message_count = message_count + 1, updated_at = now()
		WHERE id = $1`, conversationID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) ChatHistory(ctx context.Context, conversationID string) ([]ChatMessage, error) {
	rows, err := p.pool.Query(ctx, `SELECT role, content, created_at FROM chat_messages WHERE conversation_id = $1
		ORDER BY id`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatMessage{}
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(&m.Role, &m.Content, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (p *Postgres) CountVisitorMessagesSince(ctx context.Context, visitor string, since time.Time) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM chat_messages m JOIN chat_conversations c ON c.id = m.conversation_id
		WHERE c.visitor = $1 AND m.role = 'user' AND m.created_at >= $2`, visitor, since).Scan(&n)
	return n, err
}

const conversationSelect = `
	SELECT c.id, COALESCE(a.name, ''), COALESCE(a.email, ''), c.message_count,
		COALESCE((SELECT content FROM chat_messages m WHERE m.conversation_id = c.id AND m.role = 'user' ORDER BY id LIMIT 1), ''),
		c.created_at, c.updated_at
	FROM chat_conversations c LEFT JOIN student_accounts a ON a.id = c.student_id`

func scanConversation(row pgx.Row) (ChatConversation, error) {
	var c ChatConversation
	err := row.Scan(&c.ID, &c.StudentName, &c.StudentEmail, &c.MessageCount, &c.Preview, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (p *Postgres) ListConversations(ctx context.Context, limit, offset int) ([]ChatConversation, int, error) {
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM chat_conversations WHERE message_count > 0`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := p.pool.Query(ctx, conversationSelect+` WHERE c.message_count > 0 ORDER BY c.updated_at DESC
		LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ChatConversation{}
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}

func (p *Postgres) GetConversation(ctx context.Context, id string) (ChatConversation, error) {
	c, err := scanConversation(p.pool.QueryRow(ctx, conversationSelect+` WHERE c.id = $1`, id))
	if err != nil {
		return c, err
	}
	c.Messages, err = p.ChatHistory(ctx, id)
	return c, err
}

// ---------- AI usage ----------

func (p *Postgres) RecordAIUsage(ctx context.Context, feature string, in, out int) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO ai_usage (feature, input_tokens, output_tokens) VALUES ($1, $2, $3)`,
		feature, in, out)
	return err
}

func (p *Postgres) AIUsageSince(ctx context.Context, since time.Time) ([]AIUsage, error) {
	rows, err := p.pool.Query(ctx, `SELECT feature, count(*), COALESCE(sum(input_tokens), 0), COALESCE(sum(output_tokens), 0)
		FROM ai_usage WHERE created_at >= $1 GROUP BY feature ORDER BY feature`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIUsage{}
	for rows.Next() {
		var u AIUsage
		if err := rows.Scan(&u.Feature, &u.Calls, &u.InputTokens, &u.OutputTokens); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ---------- Guides ----------

const guideCols = `slug, title, summary, topic, body, sources, to_char(verified_on, 'YYYY-MM-DD'), change_note, published, created_at, updated_at`

func scanGuide(row pgx.Row) (Guide, error) {
	var g Guide
	err := row.Scan(&g.Slug, &g.Title, &g.Summary, &g.Topic, &g.Body, &g.Sources, &g.VerifiedOn, &g.ChangeNote,
		&g.Published, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, ErrNotFound
	}
	return g, err
}

func (p *Postgres) ListGuides(ctx context.Context, publishedOnly bool) ([]Guide, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+guideCols+` FROM guides WHERE published OR NOT $1
		ORDER BY updated_at DESC`, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Guide{}
	for rows.Next() {
		g, err := scanGuide(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (p *Postgres) GetGuide(ctx context.Context, slug string) (Guide, error) {
	return scanGuide(p.pool.QueryRow(ctx, `SELECT `+guideCols+` FROM guides WHERE slug = $1`, slug))
}

func (p *Postgres) CreateGuide(ctx context.Context, g Guide) (Guide, error) {
	out, err := scanGuide(p.pool.QueryRow(ctx, `INSERT INTO guides (slug, title, summary, topic, body, sources,
		verified_on, change_note, published) VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9) RETURNING `+guideCols,
		g.Slug, g.Title, g.Summary, g.Topic, g.Body, g.Sources, g.VerifiedOn, g.ChangeNote, g.Published))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return out, ErrConflict
	}
	return out, err
}

func (p *Postgres) UpdateGuide(ctx context.Context, g Guide) (Guide, error) {
	return scanGuide(p.pool.QueryRow(ctx, `UPDATE guides SET title = $2, summary = $3, topic = $4, body = $5,
		sources = $6, verified_on = $7::date, change_note = $8, published = $9, updated_at = now()
		WHERE slug = $1 RETURNING `+guideCols,
		g.Slug, g.Title, g.Summary, g.Topic, g.Body, g.Sources, g.VerifiedOn, g.ChangeNote, g.Published))
}

func (p *Postgres) DeleteGuide(ctx context.Context, slug string) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM guides WHERE slug = $1`, slug)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
