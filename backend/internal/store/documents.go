package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Application documents: what each application needs, the person's files and staff review.
// See docs/plans/application-documents.md.

var (
	DocumentStatuses = []string{"missing", "uploaded", "approved", "rejected", "not_needed"}
	// The main path of an application, in order. Documents are collected during one of these
	// stages and needed before the application moves past it.
	StagePath = []string{"documents", "applied", "offer", "deposit", "cas_coe", "visa_lodged", "visa_granted", "ready_to_fly", "departed", "enrolled"}
)

type DocumentType struct {
	ID       int64  `json:"id"`
	Key      string `json:"key"`
	Name     string `json:"name"`
	Help     string `json:"help"`
	MaxFiles int    `json:"maxFiles"`
	Active   bool   `json:"active"`
	Sort     int    `json:"sort"`
}

type ChecklistItem struct {
	TypeID   int64  `json:"typeId"`
	TypeName string `json:"typeName"`
	Stage    string `json:"stage"`
	Required bool   `json:"required"`
	Note     string `json:"note"`
	Sort     int    `json:"sort"`
}

type DocumentChecklist struct {
	ID          int64           `json:"id"`
	Country     string          `json:"country"`
	ServiceID   *int64          `json:"serviceId"`
	ServiceName string          `json:"serviceName"`
	Name        string          `json:"name"`
	SourceURL   string          `json:"sourceUrl"`
	CheckedOn   *string         `json:"checkedOn"`
	Active      bool            `json:"active"`
	UpdatedAt   time.Time       `json:"updatedAt"`
	Items       []ChecklistItem `json:"items"`
}

type PersonDocument struct {
	ID          int64     `json:"id"`
	PersonKey   string    `json:"-"`
	TypeID      int64     `json:"typeId"`
	TypeName    string    `json:"typeName"`
	FileName    string    `json:"fileName"`
	StoredName  string    `json:"-"`
	ContentType string    `json:"contentType"`
	SizeBytes   int64     `json:"sizeBytes"`
	SHA256      string    `json:"-"`
	UploadedBy  string    `json:"uploadedBy"` // staff name; "" = the student
	StaffID     *int64    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
}

// AppDocument is one document type as it applies to one application.
type AppDocument struct {
	TypeID     int64            `json:"typeId"`
	Key        string           `json:"key"`
	Name       string           `json:"name"`
	Help       string           `json:"help"`
	MaxFiles   int              `json:"maxFiles"`
	Stage      string           `json:"stage"` // "" = not on the checklist (e.g. "Other")
	Required   bool             `json:"required"`
	Note       string           `json:"note"`
	Status     string           `json:"status"`
	Reason     string           `json:"reason"`
	ReviewedBy string           `json:"reviewedBy"`
	ReviewedAt *time.Time       `json:"reviewedAt"`
	Files      []PersonDocument `json:"files"`
}

type AppDocuments struct {
	ChecklistID   *int64        `json:"checklistId"`
	ChecklistName string        `json:"checklistName"`
	SourceURL     string        `json:"sourceUrl"`
	Items         []AppDocument `json:"items"`
}

// DocCount summarises an application's documents for the board.
type DocCount struct {
	Required int `json:"required"`
	Done     int `json:"done"`     // approved or not needed
	ToReview int `json:"toReview"` // uploaded, waiting for staff
}

// DocumentsMissingError is returned when a stage change needs documents that are not approved yet.
type DocumentsMissingError struct{ Missing []string }

func (e *DocumentsMissingError) Error() string {
	return "documents missing: " + strings.Join(e.Missing, ", ")
}

func stageIndex(s string) int { return slices.Index(StagePath, s) }

// ---------- Types ----------

func (p *Postgres) ListDocumentTypes(ctx context.Context) ([]DocumentType, error) {
	rows, err := p.pool.Query(ctx, `SELECT id, key, name, help, max_files, active, sort FROM document_types ORDER BY sort, name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DocumentType])
}

func (p *Postgres) GetDocumentType(ctx context.Context, id int64) (DocumentType, error) {
	rows, err := p.pool.Query(ctx, `SELECT id, key, name, help, max_files, active, sort FROM document_types WHERE id = $1`, id)
	if err != nil {
		return DocumentType{}, err
	}
	t, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[DocumentType])
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// SaveDocumentType adds or edits a type; the key never changes once saved.
func (p *Postgres) SaveDocumentType(ctx context.Context, t *DocumentType) error {
	if t.ID == 0 {
		err := p.pool.QueryRow(ctx, `INSERT INTO document_types (key, name, help, max_files, active, sort) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			t.Key, t.Name, t.Help, t.MaxFiles, t.Active, t.Sort).Scan(&t.ID)
		return uniqueErr(err)
	}
	err := p.pool.QueryRow(ctx, `UPDATE document_types SET name = $2, help = $3, max_files = $4, active = $5, sort = $6 WHERE id = $1 RETURNING key`,
		t.ID, t.Name, t.Help, t.MaxFiles, t.Active, t.Sort).Scan(&t.Key)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ---------- Checklists ----------

func (p *Postgres) ListDocumentChecklists(ctx context.Context) ([]DocumentChecklist, error) {
	rows, err := p.pool.Query(ctx, `SELECT c.id, c.country, c.service_id, COALESCE(s.name, ''), c.name, c.source_url, to_char(c.checked_on, 'YYYY-MM-DD'),
			c.active, c.updated_at,
			COALESCE((SELECT json_agg(json_build_object('typeId', i.type_id, 'typeName', t.name, 'stage', i.stage, 'required', i.required,
				'note', i.note, 'sort', i.sort) ORDER BY array_position($1::text[], i.stage), i.sort, t.sort)
				FROM document_checklist_items i JOIN document_types t ON t.id = i.type_id WHERE i.checklist_id = c.id), '[]')
		FROM document_checklists c LEFT JOIN services s ON s.id = c.service_id
		ORDER BY c.active DESC, c.country, s.name NULLS FIRST`, StagePath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocumentChecklist{}
	for rows.Next() {
		var c DocumentChecklist
		if err := rows.Scan(&c.ID, &c.Country, &c.ServiceID, &c.ServiceName, &c.Name, &c.SourceURL, &c.CheckedOn, &c.Active, &c.UpdatedAt, &c.Items); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaveDocumentChecklist adds or edits a checklist and replaces its items.
func (p *Postgres) SaveDocumentChecklist(ctx context.Context, c *DocumentChecklist) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if c.ID == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO document_checklists (country, service_id, name, source_url, checked_on, active)
			VALUES ($1, $2, $3, $4, $5::date, $6) RETURNING id`, c.Country, c.ServiceID, c.Name, c.SourceURL, dateOrNil(c.CheckedOn), c.Active).Scan(&c.ID)
	} else {
		var tag interface{ RowsAffected() int64 }
		tag, err = tx.Exec(ctx, `UPDATE document_checklists SET country = $2, service_id = $3, name = $4, source_url = $5, checked_on = $6::date,
			active = $7, updated_at = now() WHERE id = $1`, c.ID, c.Country, c.ServiceID, c.Name, c.SourceURL, dateOrNil(c.CheckedOn), c.Active)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
	}
	if err != nil {
		return uniqueErr(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM document_checklist_items WHERE checklist_id = $1`, c.ID); err != nil {
		return err
	}
	for _, it := range c.Items {
		if _, err := tx.Exec(ctx, `INSERT INTO document_checklist_items (checklist_id, type_id, stage, required, note, sort) VALUES ($1, $2, $3, $4, $5, $6)`,
			c.ID, it.TypeID, it.Stage, it.Required, it.Note, it.Sort); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (p *Postgres) DeleteDocumentChecklist(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM document_checklists WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ---------- Files ----------

const personDocCols = `d.id, d.person_key, d.type_id, t.name, d.file_name, d.stored_name, d.content_type, d.size_bytes, d.sha256,
	COALESCE(u.name, ''), d.uploaded_by_staff, d.created_at`
const personDocFrom = ` FROM person_documents d JOIN document_types t ON t.id = d.type_id LEFT JOIN admin_users u ON u.id = d.uploaded_by_staff `

func (p *Postgres) GetPersonDocument(ctx context.Context, id int64) (PersonDocument, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+personDocCols+personDocFrom+`WHERE d.id = $1`, id)
	if err != nil {
		return PersonDocument{}, err
	}
	d, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[PersonDocument])
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

func (p *Postgres) PersonDocuments(ctx context.Context, key string) ([]PersonDocument, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+personDocCols+personDocFrom+`WHERE d.person_key = $1 ORDER BY t.sort, d.created_at`, key)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PersonDocument])
}

// PersonDocumentUsage is how many bytes a person's files take, and how many files of a type they have.
func (p *Postgres) PersonDocumentUsage(ctx context.Context, key string, typeID int64) (bytes int64, ofType int, err error) {
	err = p.pool.QueryRow(ctx, `SELECT COALESCE(sum(size_bytes), 0)::bigint, count(*) FILTER (WHERE type_id = $2)::int
		FROM person_documents WHERE person_key = $1`, key, typeID).Scan(&bytes, &ofType)
	return
}

// AddPersonDocument records a stored file and marks it for review on the person's
// open applications where the document was missing or sent back.
func (p *Postgres) AddPersonDocument(ctx context.Context, d *PersonDocument) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := tx.QueryRow(ctx, `INSERT INTO person_documents (person_key, type_id, file_name, stored_name, content_type, size_bytes, sha256, uploaded_by_staff)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id, created_at`,
		d.PersonKey, d.TypeID, d.FileName, d.StoredName, d.ContentType, d.SizeBytes, d.SHA256, d.StaffID).Scan(&d.ID, &d.CreatedAt); err != nil {
		return err
	}
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM document_types WHERE id = $1`, d.TypeID).Scan(&name); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `INSERT INTO application_documents (application_id, type_id, status)
		SELECT a.id, $2, 'uploaded' FROM applications a WHERE a.person_key = $1 AND a.stage NOT IN ('withdrawn', 'visa_refused')
		ON CONFLICT (application_id, type_id) DO UPDATE SET status = 'uploaded', reason = '', updated_at = now()
			WHERE application_documents.status IN ('missing', 'rejected')
		RETURNING application_id`, d.PersonKey, d.TypeID)
	if err != nil {
		return err
	}
	apps, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	by := int64(0)
	if d.StaffID != nil {
		by = *d.StaffID
	}
	for _, a := range apps {
		if err := logEvents(ctx, tx, "application_events", "application_id", a, by, [][3]string{{"document: " + name, "", "uploaded " + d.FileName}}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// DeletePersonDocument removes the record; when the person has no file of that type
// left, uploaded or approved statuses go back to missing. Returns the stored name.
func (p *Postgres) DeletePersonDocument(ctx context.Context, id int64, by int64) (string, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var key, stored, file, name string
	var typeID int64
	err = tx.QueryRow(ctx, `DELETE FROM person_documents d USING document_types t WHERE d.id = $1 AND t.id = d.type_id
		RETURNING d.person_key, d.type_id, d.stored_name, d.file_name, t.name`, id).Scan(&key, &typeID, &stored, &file, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	rows, err := tx.Query(ctx, `UPDATE application_documents ad SET status = 'missing', reason = '', updated_at = now()
		FROM applications a WHERE a.id = ad.application_id AND a.person_key = $1 AND ad.type_id = $2 AND ad.status IN ('uploaded', 'approved')
		AND NOT EXISTS (SELECT 1 FROM person_documents d WHERE d.person_key = $1 AND d.type_id = $2) RETURNING ad.application_id`, key, typeID)
	if err != nil {
		return "", err
	}
	apps, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return "", err
	}
	all, err := tx.Query(ctx, `SELECT id FROM applications WHERE person_key = $1`, key)
	if err != nil {
		return "", err
	}
	ids, err := pgx.CollectRows(all, pgx.RowTo[int64])
	if err != nil {
		return "", err
	}
	for _, a := range ids {
		change := "removed " + file
		if slices.Contains(apps, a) {
			change += "; now missing"
		}
		if err := logEvents(ctx, tx, "application_events", "application_id", a, by, [][3]string{{"document: " + name, "", change}}); err != nil {
			return "", err
		}
	}
	return stored, tx.Commit(ctx)
}

func (p *Postgres) LogDocumentAccess(ctx context.Context, docID, by int64, student bool) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO document_access_log (document_id, by_user, by_student) VALUES ($1, NULLIF($2, 0), $3)`, docID, by, student)
	return err
}

// PersonDocumentNames lists the stored files of a person (to delete them from disk).
func (p *Postgres) PersonDocumentNames(ctx context.Context, key string) ([]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT stored_name FROM person_documents WHERE person_key = $1`, key)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ---------- Per application ----------

// ApplicationDocuments lists what an application needs (its active checklist), plus any
// other type the person has files for or that has a status, with the person's files.
func (p *Postgres) ApplicationDocuments(ctx context.Context, appID int64) (AppDocuments, error) {
	var out AppDocuments
	var key string
	err := p.pool.QueryRow(ctx, `SELECT a.person_key, c.id, COALESCE(c.name, ''), COALESCE(c.source_url, '')
		FROM applications a LEFT JOIN document_checklists c ON c.id = kansas_app_checklist(a.country, a.service_id) WHERE a.id = $1`, appID).
		Scan(&key, &out.ChecklistID, &out.ChecklistName, &out.SourceURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	rows, err := p.pool.Query(ctx, `
		SELECT t.id, t.key, t.name, t.help, t.max_files, COALESCE(i.stage, ''), COALESCE(i.required, false), COALESCE(i.note, ''),
			COALESCE(ad.status, 'missing'), COALESCE(ad.reason, ''), COALESCE(u.name, ''), ad.reviewed_at
		FROM document_types t
		LEFT JOIN document_checklist_items i ON i.type_id = t.id AND i.checklist_id = $2
		LEFT JOIN application_documents ad ON ad.application_id = $1 AND ad.type_id = t.id
		LEFT JOIN admin_users u ON u.id = ad.reviewed_by
		WHERE i.type_id IS NOT NULL
		   OR (ad.type_id IS NOT NULL AND ad.status <> 'missing')
		   OR EXISTS (SELECT 1 FROM person_documents d WHERE d.person_key = $3 AND d.type_id = t.id)
		   OR EXISTS (SELECT 1 FROM visa_request_documents rd JOIN visa_requests r ON r.id = rd.request_id JOIN visas v ON v.id = r.visa_id
				WHERE v.application_id = $1 AND rd.type_id = t.id AND r.status = 'open')
		ORDER BY i.stage IS NULL, array_position($4::text[], i.stage), i.sort, t.sort`, appID, out.ChecklistID, key, StagePath)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Items = []AppDocument{}
	for rows.Next() {
		var d AppDocument
		if err := rows.Scan(&d.TypeID, &d.Key, &d.Name, &d.Help, &d.MaxFiles, &d.Stage, &d.Required, &d.Note, &d.Status, &d.Reason, &d.ReviewedBy, &d.ReviewedAt); err != nil {
			return out, err
		}
		d.Files = []PersonDocument{}
		out.Items = append(out.Items, d)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	files, err := p.PersonDocuments(ctx, key)
	if err != nil {
		return out, err
	}
	for _, f := range files {
		for i := range out.Items {
			if out.Items[i].TypeID == f.TypeID {
				out.Items[i].Files = append(out.Items[i].Files, f)
			}
		}
	}
	return out, nil
}

// SetDocumentStatus records a review: approved, rejected (with a reason), not_needed, or back to missing/uploaded.
func (p *Postgres) SetDocumentStatus(ctx context.Context, appID, typeID int64, status, reason string, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var name, old string
	err = tx.QueryRow(ctx, `SELECT t.name, COALESCE(ad.status, 'missing') FROM applications a JOIN document_types t ON t.id = $2
		LEFT JOIN application_documents ad ON ad.application_id = a.id AND ad.type_id = t.id WHERE a.id = $1 FOR UPDATE OF a`, appID, typeID).Scan(&name, &old)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO application_documents (application_id, type_id, status, reason, reviewed_by, reviewed_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, 0), now())
		ON CONFLICT (application_id, type_id) DO UPDATE SET status = EXCLUDED.status, reason = EXCLUDED.reason,
			reviewed_by = EXCLUDED.reviewed_by, reviewed_at = now(), updated_at = now()`, appID, typeID, status, reason, by); err != nil {
		return err
	}
	label := statusWords[status]
	if reason != "" {
		label += ": " + reason
	}
	if err := logEvents(ctx, tx, "application_events", "application_id", appID, by, [][3]string{{"document: " + name, statusWords[old], label}}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE applications SET updated_at = now() WHERE id = $1`, appID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var statusWords = map[string]string{"missing": "missing", "uploaded": "waiting for review", "approved": "approved",
	"rejected": "new copy needed", "not_needed": "not needed"}

// missingForStage lists required documents of stages before target that are not approved
// or marked not needed. Empty when the application's country has no active checklist.
func missingForStage(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, appID int64, target string) ([]string, error) {
	ti := stageIndex(target)
	if ti <= 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT t.name FROM applications a
		JOIN document_checklist_items i ON i.checklist_id = kansas_app_checklist(a.country, a.service_id)
		JOIN document_types t ON t.id = i.type_id
		LEFT JOIN application_documents ad ON ad.application_id = a.id AND ad.type_id = i.type_id
		WHERE a.id = $1 AND i.required AND array_position($2::text[], i.stage) <= $3
		  AND COALESCE(ad.status, 'missing') NOT IN ('approved', 'not_needed')
		ORDER BY array_position($2::text[], i.stage), i.sort, t.sort`, appID, StagePath, ti) // array_position is 1-based: <= ti means index < ti
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (p *Postgres) MissingForStage(ctx context.Context, appID int64, target string) ([]string, error) {
	return missingForStage(ctx, p.pool, appID, target)
}

// DocCounts summarises documents for a set of applications.
func (p *Postgres) DocCounts(ctx context.Context, ids []int64) (map[int64]DocCount, error) {
	out := map[int64]DocCount{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := p.pool.Query(ctx, `SELECT a.id,
			count(*) FILTER (WHERE i.required)::int,
			count(*) FILTER (WHERE i.required AND ad.status IN ('approved', 'not_needed'))::int,
			(SELECT count(*) FROM application_documents x WHERE x.application_id = a.id AND x.status = 'uploaded')::int
		FROM applications a
		LEFT JOIN document_checklist_items i ON i.checklist_id = kansas_app_checklist(a.country, a.service_id)
		LEFT JOIN application_documents ad ON ad.application_id = a.id AND ad.type_id = i.type_id
		WHERE a.id = ANY($1) GROUP BY a.id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var c DocCount
		if err := rows.Scan(&id, &c.Required, &c.Done, &c.ToReview); err != nil {
			return nil, err
		}
		out[id] = c
	}
	return out, rows.Err()
}

// DocumentsToReview counts uploaded documents waiting for staff on open applications
// (only the given owner's when owner > 0).
func (p *Postgres) DocumentsToReview(ctx context.Context, owner int64) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM application_documents ad JOIN applications a ON a.id = ad.application_id
		WHERE ad.status = 'uploaded' AND a.stage NOT IN ('withdrawn', 'visa_refused', 'enrolled') AND ($1 = 0 OR a.owner_id = $1)`, owner).Scan(&n)
	return n, err
}

// ---------- Reminders ----------

type DocumentReminder struct {
	ApplicationID int64
	Email         string
	Name          string
	Country       string
	University    string
	Missing       []string
	Rejected      []string
}

// DueDocumentReminders lists open applications with an active checklist whose student
// (with an email) has documents of the current or earlier stages missing or sent back,
// and was not reminded in the last `every`.
func (p *Postgres) DueDocumentReminders(ctx context.Context, every time.Duration) ([]DocumentReminder, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT a.id, pe.email, pe.name, a.country, a.university,
			array_agg(t.name ORDER BY i.sort) FILTER (WHERE COALESCE(ad.status, 'missing') = 'missing'),
			array_agg(t.name ORDER BY i.sort) FILTER (WHERE ad.status = 'rejected')
		FROM applications a
		JOIN LATERAL (SELECT e.name, e.email FROM enquiries e WHERE e.person_key = a.person_key AND e.email <> ''
			ORDER BY e.created_at DESC LIMIT 1) pe ON true
		JOIN document_checklist_items i ON i.checklist_id = kansas_app_checklist(a.country, a.service_id)
		JOIN document_types t ON t.id = i.type_id
		LEFT JOIN application_documents ad ON ad.application_id = a.id AND ad.type_id = i.type_id
		WHERE a.stage = ANY($1) AND i.required
		  AND array_position($1::text[], i.stage) <= array_position($1::text[], a.stage)
		  AND COALESCE(ad.status, 'missing') IN ('missing', 'rejected')
		  AND (a.documents_reminded_at IS NULL OR a.documents_reminded_at < now() - $2::interval)
		GROUP BY a.id, pe.email, pe.name LIMIT 200`, StagePath[:8], fmt.Sprintf("%d seconds", int(every.Seconds())))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocumentReminder{}
	for rows.Next() {
		var r DocumentReminder
		if err := rows.Scan(&r.ApplicationID, &r.Email, &r.Name, &r.Country, &r.University, &r.Missing, &r.Rejected); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *Postgres) MarkDocumentsReminded(ctx context.Context, appID int64) error {
	_, err := p.pool.Exec(ctx, `UPDATE applications SET documents_reminded_at = now() WHERE id = $1`, appID)
	return err
}

type ReviewDigest struct {
	Email string
	Name  string
	Items []string // "Sita Rai: Passport"
}

// ReviewDigests lists, per staff owner, the documents waiting for review on their applications.
func (p *Postgres) ReviewDigests(ctx context.Context) ([]ReviewDigest, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT u.email, u.name, array_agg(COALESCE(pe.name, 'Someone') || ': ' || t.name ORDER BY ad.updated_at)
		FROM application_documents ad
		JOIN applications a ON a.id = ad.application_id
		JOIN admin_users u ON u.id = a.owner_id
		JOIN document_types t ON t.id = ad.type_id
		LEFT JOIN LATERAL (SELECT e.name FROM enquiries e WHERE e.person_key = a.person_key ORDER BY e.created_at DESC LIMIT 1) pe ON true
		WHERE ad.status = 'uploaded' AND a.stage NOT IN ('withdrawn', 'visa_refused', 'enrolled')
		GROUP BY u.email, u.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ReviewDigest])
}

func (p *Postgres) PurgeDocumentAccessLog(ctx context.Context, before time.Time) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM document_access_log WHERE at < $1`, before)
	return err
}
