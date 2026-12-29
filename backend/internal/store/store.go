// Package store persists the website's data in PostgreSQL.
package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists")
)

// Enquiry statuses, in workflow order.
var EnquiryStatuses = []string{"new", "contacted", "in_progress", "converted", "closed"}

// Enquiry is a contact or visa enquiry submitted from the website.
type Enquiry struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Message   string    `json:"message"`
	Course    string    `json:"course"`
	Country   string    `json:"country"`
	VisaType  string    `json:"visaType"`
	Source    string    `json:"source"`
	Status    string    `json:"status"`
	Notes     string    `json:"notes"`
	Details   []Detail  `json:"details"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// FormID and FormName are set for submissions of a lead form.
	FormID   *int64 `json:"formId"`
	FormName string `json:"formName"`
	// PersonKey groups one person's enquiries ('e:<email>' or 'p:<phone>'). Internal only.
	PersonKey string `json:"-"`
	Tracking
}

// Tracking records where a lead came from. All values are short, lower-case
// tags except LandingPath (a site path) and ReferrerHost (a host name).
type Tracking struct {
	Campaign     string `json:"campaign"` // ?src= on the link, e.g. "facebook", "seminar-bhaktapur"
	UTMSource    string `json:"utmSource"`
	UTMMedium    string `json:"utmMedium"`
	UTMCampaign  string `json:"utmCampaign"`
	ReferrerHost string `json:"referrerHost"` // site the visitor arrived from
	LandingPath  string `json:"landingPath"`  // first page they saw
	Channel      string `json:"channel"`      // link | qr | embed | website
}

// Detail is one extra answer on an enquiry, e.g. {"IELTS score", "6.5"}.
type Detail struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// EnquiryFilter narrows ListEnquiries. Zero values mean "any".
type EnquiryFilter struct {
	Query    string
	Status   string
	Source   string
	FormID   int64
	Campaign string
	Limit    int
	Offset   int
}

// EnquiryUpdate changes the fields that are non-nil.
type EnquiryUpdate struct {
	Status *string
	Notes  *string
}

// Subscriber is a newsletter sign-up.
type Subscriber struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
}

// User is an admin panel account.
type User struct {
	ID                 int64      `json:"id"`
	Email              string     `json:"email"`
	Name               string     `json:"name"`
	PasswordHash       string     `json:"-"`
	CreatedAt          time.Time  `json:"createdAt"`
	LastLoginAt        *time.Time `json:"lastLoginAt"`
	RoleID             int64      `json:"roleId"`
	RoleName           string     `json:"role"`
	Permissions        []string   `json:"permissions"`
	MustChangePassword bool       `json:"mustChangePassword"`
	WeeklySummary      bool       `json:"weeklySummary"`
}

// Can reports whether the user's role grants perm ("*" grants everything).
func (u User) Can(perm string) bool {
	for _, p := range u.Permissions {
		if p == "*" || p == perm {
			return true
		}
	}
	return false
}

// Role is a named set of admin permissions.
type Role struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Permissions []string  `json:"permissions"`
	BuiltIn     bool      `json:"builtIn"`
	Users       int       `json:"users"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Stats summarises activity for the admin dashboard.
type Stats struct {
	TotalEnquiries   int          `json:"totalEnquiries"`
	NewEnquiries     int          `json:"newEnquiries"`
	EnquiriesLast7   int          `json:"enquiriesLast7Days"`
	EnquiriesPrev7   int          `json:"enquiriesPrevious7Days"`
	TotalSubscribers int          `json:"totalSubscribers"`
	Daily            []DayCount   `json:"daily"`
	ByStatus         []LabelCount `json:"byStatus"`
	BySource         []LabelCount `json:"bySource"`
	ByCountry        []LabelCount `json:"byCountry"`
	ByCampaign       []LabelCount `json:"byCampaign"`
	ByForm           []LabelCount `json:"byForm"`
}

// LeadForm is a form built in the admin panel and shared as a link, QR code or embed.
type LeadForm struct {
	ID             int64       `json:"id"`
	Slug           string      `json:"slug"`
	Name           string      `json:"name"`
	Title          string      `json:"title"`
	Intro          string      `json:"intro"`
	Fields         []FormField `json:"fields"`
	SubmitLabel    string      `json:"submitLabel"`
	SuccessMessage string      `json:"successMessage"`
	DefaultSource  string      `json:"defaultSource"`
	Active         bool        `json:"active"`
	CreatedAt      time.Time   `json:"createdAt"`
	UpdatedAt      time.Time   `json:"updatedAt"`
	// Counts, filled by ListForms and GetForm.
	Leads      int        `json:"leads"`
	Leads30    int        `json:"leads30"`
	LastLeadAt *time.Time `json:"lastLeadAt"`
}

// FormField is one question on a lead form. Keys name, email, phone, message,
// country and course fill the enquiry's own columns; other answers go to Details.
type FormField struct {
	Key         string   `json:"key"`
	Type        string   `json:"type"`
	Label       string   `json:"label"`
	Required    bool     `json:"required"`
	Options     []string `json:"options,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Help        string   `json:"help,omitempty"`
	Preset      string   `json:"preset,omitempty"`
}

type DayCount struct {
	Day   string `json:"day"` // YYYY-MM-DD, Asia/Kathmandu
	Count int    `json:"count"`
}

type LabelCount struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Store is everything the HTTP layer needs; tests substitute a fake.
type Store interface {
	Ping(ctx context.Context) error

	CreateEnquiry(ctx context.Context, e *Enquiry) error
	ListEnquiries(ctx context.Context, f EnquiryFilter) (items []Enquiry, total int, err error)
	GetEnquiry(ctx context.Context, id int64) (Enquiry, error)
	UpdateEnquiry(ctx context.Context, id int64, u EnquiryUpdate) (Enquiry, error)
	DeleteEnquiry(ctx context.Context, id int64) error

	ListForms(ctx context.Context) ([]LeadForm, error)
	GetForm(ctx context.Context, id int64) (LeadForm, error)
	GetFormBySlug(ctx context.Context, slug string) (LeadForm, error)
	SaveForm(ctx context.Context, f *LeadForm, by int64) error
	DeleteForm(ctx context.Context, id int64) error

	ListServices(ctx context.Context, onlyActive bool) ([]Service, error)
	SaveService(ctx context.Context, s *Service) error
	ListInterests(ctx context.Context, f InterestFilter) ([]Interest, int, error)
	InterestsByPerson(ctx context.Context, key string) ([]Interest, error)
	GetInterest(ctx context.Context, id int64) (Interest, error)
	CreateInterest(ctx context.Context, i *Interest, by int64) (created bool, err error)
	UpdateInterest(ctx context.Context, id int64, u InterestUpdate, by int64) (Interest, error)
	DeleteInterest(ctx context.Context, id int64) error
	InterestEvents(ctx context.Context, id int64) ([]Event, error)
	ConvertInterest(ctx context.Context, id, by int64) (Application, error)
	ListApplications(ctx context.Context, f ApplicationFilter) ([]Application, int, error)
	ApplicationsByPerson(ctx context.Context, key string) ([]Application, error)
	GetApplication(ctx context.Context, id int64) (Application, error)
	UpdateApplication(ctx context.Context, id int64, u ApplicationUpdate, by int64) (Application, error)
	ApplicationEvents(ctx context.Context, id int64) ([]Event, error)
	PersonEnquiries(ctx context.Context, key string) ([]Enquiry, error)
	PersonKeyFor(ctx context.Context, email, phone string) (string, error)
	DeletePerson(ctx context.Context, key string) (int64, error)
	InterestStats(ctx context.Context, me int64) (InterestStats, error)

	// Quotations
	ListRates(ctx context.Context) ([]ExchangeRate, error)
	SetRates(ctx context.Context, rates map[string]*float64, by int64) error
	ListQuoteTemplates(ctx context.Context, onlyActive bool) ([]QuoteTemplate, error)
	GetQuoteTemplate(ctx context.Context, id int64) (QuoteTemplate, error)
	SaveQuoteTemplate(ctx context.Context, t *QuoteTemplate, by int64) error
	DeleteQuoteTemplate(ctx context.Context, id int64) error
	GetQuotation(ctx context.Context, id int64) (Quotation, error)
	CreateQuotation(ctx context.Context, q *Quotation, by int64) error
	UpdateQuotation(ctx context.Context, q *Quotation) error
	DeleteQuotation(ctx context.Context, id int64) error
	SendQuotation(ctx context.Context, id int64, s QuoteSend, by int64) (Quotation, error)
	ReviseQuotation(ctx context.Context, id, by int64) (Quotation, error)
	RevokeQuotation(ctx context.Context, id, by int64) error
	MarkQuoteReplyHandled(ctx context.Context, id, by int64) error
	QuotationEvents(ctx context.Context, id int64) ([]Event, error)
	QuotationsByPerson(ctx context.Context, key string) ([]Quotation, error)
	ListQuotations(ctx context.Context, f QuotationFilter) ([]Quotation, int, error)
	QuotationByToken(ctx context.Context, token string) (Quotation, error)
	OpenQuotesForPerson(ctx context.Context, key string, exceptID int64) ([]Quotation, error)
	RecordQuoteView(ctx context.Context, id int64) error
	RespondQuotation(ctx context.Context, id int64, response, note string) error
	ExpireQuotations(ctx context.Context) (int64, error)
	QuoteStats(ctx context.Context, me int64) (QuoteStats, error)

	// Application documents
	ListDocumentTypes(ctx context.Context) ([]DocumentType, error)
	GetDocumentType(ctx context.Context, id int64) (DocumentType, error)
	SaveDocumentType(ctx context.Context, t *DocumentType) error
	ListDocumentChecklists(ctx context.Context) ([]DocumentChecklist, error)
	SaveDocumentChecklist(ctx context.Context, c *DocumentChecklist) error
	DeleteDocumentChecklist(ctx context.Context, id int64) error
	GetPersonDocument(ctx context.Context, id int64) (PersonDocument, error)
	PersonDocuments(ctx context.Context, key string) ([]PersonDocument, error)
	PersonDocumentUsage(ctx context.Context, key string, typeID int64) (int64, int, error)
	AddPersonDocument(ctx context.Context, d *PersonDocument) error
	DeletePersonDocument(ctx context.Context, id int64, by int64) (string, error)
	LogDocumentAccess(ctx context.Context, docID, by int64, student bool) error
	PersonDocumentNames(ctx context.Context, key string) ([]string, error)
	ApplicationDocuments(ctx context.Context, appID int64) (AppDocuments, error)
	SetDocumentStatus(ctx context.Context, appID, typeID int64, status, reason string, by int64) error
	MissingForStage(ctx context.Context, appID int64, target string) ([]string, error)

	// Visa stage
	GetVisa(ctx context.Context, id int64) (Visa, error)
	VisaForApplication(ctx context.Context, appID int64) (Visa, error)
	EnsureVisa(ctx context.Context, appID int64) (Visa, error)
	VisasByPerson(ctx context.Context, key string) ([]Visa, error)
	UpdateVisa(ctx context.Context, id int64, u VisaUpdate, by int64) (Visa, error)
	GetVisaAppointment(ctx context.Context, id int64) (VisaAppointment, error)
	SaveVisaAppointment(ctx context.Context, a *VisaAppointment, by int64) error
	DeleteVisaAppointment(ctx context.Context, id, by int64) error
	GetVisaRequest(ctx context.Context, id int64) (VisaRequest, error)
	SaveVisaRequest(ctx context.Context, r *VisaRequest, by int64) error
	RecordVisaDecision(ctx context.Context, visaID int64, d VisaDecision, by int64) (Visa, error)
	ListVisaWaits(ctx context.Context) ([]VisaWait, error)
	SaveVisaWaits(ctx context.Context, list []VisaWait) error
	VisaFlags(ctx context.Context, appIDs []int64) (map[int64]VisaFlag, error)
	VisaWeekView(ctx context.Context, from, to time.Time, owner int64) (VisaWeek, error)
	DueVisaReminders(ctx context.Context, now time.Time) ([]VisaReminder, error)
	MarkVisaReminded(ctx context.Context, r VisaReminder) error
	VisaDigests(ctx context.Context) ([]VisaDigest, error)
	RefusalRecipients(ctx context.Context, appID int64) ([]string, error)

	// Partners and invoicing
	ListPartners(ctx context.Context, q string, all bool) ([]Partner, error)
	GetPartner(ctx context.Context, id int64) (Partner, error)
	SavePartner(ctx context.Context, pt *Partner) error
	SavePartnerCommission(ctx context.Context, c *PartnerCommission) error
	DeletePartnerCommission(ctx context.Context, partnerID, id int64) error
	ApplicationMoney(ctx context.Context, appID int64) (AppMoney, error)
	UpdateApplicationMoney(ctx context.Context, appID int64, u AppMoneyUpdate, by int64) error
	AddInvoiceSchedule(ctx context.Context, s *InvoiceSchedule, by int64) error
	DeleteInvoiceSchedule(ctx context.Context, appID, id int64) error
	InvoicesDue(ctx context.Context) ([]DueItem, error)
	ListInvoices(ctx context.Context, f InvoiceFilter) ([]Invoice, int, error)
	GetInvoice(ctx context.Context, id int64) (Invoice, error)
	InvoiceEvents(ctx context.Context, id int64) ([]Event, error)
	SaveDraftInvoice(ctx context.Context, inv *Invoice, scheduleIDs []int64, by int64) error
	DeleteDraftInvoice(ctx context.Context, id int64) error
	IssueInvoice(ctx context.Context, id int64, prefix, issueDate, dueDate string, by int64) (string, error)
	AddInvoicePayment(ctx context.Context, invoiceID int64, pay *InvoicePayment, by int64) error
	DeleteInvoicePayment(ctx context.Context, invoiceID, paymentID, by int64) error
	VoidInvoice(ctx context.Context, id int64, reason string, by int64) error
	MarkInvoiceEmailed(ctx context.Context, id, by int64, to string) error
	InvoiceStats(ctx context.Context) (InvoiceStats, error)
	PersonKeyForEnquiry(ctx context.Context, enquiryID int64) (string, string, error)
	PersonEmail(ctx context.Context, key string) (string, error)

	// Tasks
	ListTasks(ctx context.Context, f TaskFilter) ([]Task, int, error)
	MyTaskCounts(ctx context.Context, userID int64) (TaskCounts, error)
	TeamTaskLoad(ctx context.Context) ([]TeamLoad, error)
	GetTask(ctx context.Context, id int64) (Task, error)
	TaskEvents(ctx context.Context, id int64) ([]Event, error)
	CreateTask(ctx context.Context, t *Task, link TaskLink, by int64) error
	UpdateTask(ctx context.Context, id int64, u TaskUpdate, by int64) (Task, Task, error)
	SetTaskStatus(ctx context.Context, id int64, status string, by int64, today string) (*int64, error)
	AddTaskComment(ctx context.Context, taskID int64, body string, by int64) error
	DeleteTaskComment(ctx context.Context, taskID, commentID, by int64, anyAuthor bool) error
	FollowUpsDue(ctx context.Context, ownerID int64, days int) ([]FollowUp, error)
	TaskDigests(ctx context.Context) ([]TaskDigest, error)
	StaffEmail(ctx context.Context, id int64) (string, string, error)

	// Office check-in
	CreateVisit(ctx context.Context, v *OfficeVisit, by int64) error
	ListVisits(ctx context.Context, day, personKey string) ([]OfficeVisit, error)
	GetVisit(ctx context.Context, id int64) (OfficeVisit, error)
	UpdateVisit(ctx context.Context, id int64, a VisitAction, by int64) error
	VisitByToken(ctx context.Context, token string) (VisitorStatus, error)
	VisitStatsBetween(ctx context.Context, from, to string) (VisitStats, error)
	CloseOldVisits(ctx context.Context) (int64, error)

	ListTemplates(ctx context.Context, archived bool) ([]MessageTemplate, error)
	GetTemplate(ctx context.Context, id int64) (MessageTemplate, error)
	SaveTemplate(ctx context.Context, t MessageTemplate, by int64) (MessageTemplate, error)
	GetMessage(ctx context.Context, id int64) (Message, error)
	CreateMessage(ctx context.Context, m Message) (Message, error)
	FinishMessage(ctx context.Context, id int64, sendErr string) error
	MoveMessage(ctx context.Context, id int64, from, to string) (Message, error)
	ListMessages(ctx context.Context, f MessageFilter) ([]Message, int, error)
	ClaimQueuedMessages(ctx context.Context, channel string, limit int) ([]Message, int, error)
	MessagesSentSince(ctx context.Context, by int64, since time.Time) (int, error)

	ListCampaigns(ctx context.Context) ([]Campaign, error)
	GetCampaign(ctx context.Context, id int64) (Campaign, error)
	SaveCampaign(ctx context.Context, c Campaign, by int64) (Campaign, error)
	DeleteDraftCampaign(ctx context.Context, id int64) error
	AudiencePeople(ctx context.Context, a CampaignAudience, limit int) ([]AudiencePerson, error)
	OptOutSet(ctx context.Context) (map[string]bool, error)
	StartCampaign(ctx context.Context, id, by int64, list []Recipient) (Campaign, error)
	MoveCampaign(ctx context.Context, id int64, from []string, to string) (Campaign, error)
	ListRecipients(ctx context.Context, id int64, status string, limit, offset int) ([]Recipient, int, error)
	ClaimRecipients(ctx context.Context, channel string, limit int) ([]ClaimedRecipient, error)
	FinishRecipient(ctx context.Context, id int64, status, errText string) error
	FinishCampaigns(ctx context.Context) error
	FailInterruptedRecipients(ctx context.Context) (int64, error)
	RecipientByToken(ctx context.Context, token string) (Recipient, string, bool, error)
	Unsubscribe(ctx context.Context, token string) error
	ListOptOuts(ctx context.Context, q string, limit, offset int) ([]OptOut, int, error)
	AddOptOut(ctx context.Context, address, channel, note string, by int64) error
	DeleteOptOut(ctx context.Context, id int64) error
	DocCounts(ctx context.Context, ids []int64) (map[int64]DocCount, error)
	DocumentsToReview(ctx context.Context, owner int64) (int, error)
	DueDocumentReminders(ctx context.Context, every time.Duration) ([]DocumentReminder, error)
	MarkDocumentsReminded(ctx context.Context, appID int64) error
	ReviewDigests(ctx context.Context) ([]ReviewDigest, error)
	PurgeDocumentAccessLog(ctx context.Context, before time.Time) error

	// Pre-departure
	GetDeparture(ctx context.Context, id int64) (Departure, error)
	EnsureDeparture(ctx context.Context, applicationID int64) (Departure, error)
	DepartureIDForApplication(ctx context.Context, applicationID int64) (int64, error)
	DeparturesByPerson(ctx context.Context, key string) ([]Departure, error)
	ListDepartures(ctx context.Context, f DepartureFilter) ([]Departure, int, error)
	UpdateDeparture(ctx context.Context, id int64, u DepartureUpdate, by int64) (Departure, error)
	DepartureEvents(ctx context.Context, id int64) ([]Event, error)
	DepartureTaskStates(ctx context.Context, id int64) ([]TaskState, error)
	SetDepartureTask(ctx context.Context, id int64, key string, done bool, by int64) error
	ListDepartureTasks(ctx context.Context) ([]DepartureTask, error)
	SaveDepartureTask(ctx context.Context, t *DepartureTask) error
	CountryGuide(ctx context.Context, country string) ([]GuideSection, error)
	SaveGuideSection(ctx context.Context, g GuideSection, by int64) error
	GuideCountries(ctx context.Context) ([]GuideCountry, error)
	ListBriefings(ctx context.Context) ([]Briefing, error)
	GetBriefing(ctx context.Context, id int64) (Briefing, error)
	SaveBriefing(ctx context.Context, b *Briefing, by int64) error
	DeleteBriefing(ctx context.Context, id int64) error
	InviteToBriefing(ctx context.Context, briefingID int64, departureIDs []int64, by int64) (int64, error)

	Subscribe(ctx context.Context, email string) (created bool, err error)
	ListSubscribers(ctx context.Context, query string, limit, offset int) (items []Subscriber, total int, err error)
	DeleteSubscriber(ctx context.Context, id int64) error

	Stats(ctx context.Context) (Stats, error)

	CreateUser(ctx context.Context, email, name, passwordHash string, roleID int64, mustChange bool) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUser(ctx context.Context, id int64) (User, error)
	ListUsers(ctx context.Context) ([]User, error)
	DeleteUser(ctx context.Context, id int64) error
	SetPassword(ctx context.Context, id int64, passwordHash string, mustChange bool) error
	SetUserRole(ctx context.Context, id, roleID int64) error

	ListRoles(ctx context.Context) ([]Role, error)
	GetRole(ctx context.Context, id int64) (Role, error)
	GetRoleByName(ctx context.Context, name string) (Role, error)
	SaveRole(ctx context.Context, r Role) (Role, error) // id 0 creates
	DeleteRole(ctx context.Context, id int64) error
	CountUsersWith(ctx context.Context, perm string) (int, error)
	CountUsers(ctx context.Context) (int, error)

	CreateSession(ctx context.Context, tokenHash []byte, userID int64, expires time.Time) error
	SessionUser(ctx context.Context, tokenHash []byte) (User, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error
	DeleteOtherSessions(ctx context.Context, userID int64, keep []byte) error

	ContentStore
	PushStore
	PortalStore
	AnalyticsStore
	ReportStore
	AutomationStore
	CourseStore
	UniversityStore
	AcademicStore
	IELTSStore

	ListBlogPosts(ctx context.Context, publishedOnly bool, tag string, limit int) ([]BlogPost, error)
	GetBlogPost(ctx context.Context, slug string) (BlogPost, error)
	GetBlogPostByID(ctx context.Context, id int64) (BlogPost, error)
	SaveBlogPost(ctx context.Context, b BlogPost) (BlogPost, error)
	DeleteBlogPost(ctx context.Context, id int64) error
}

// Postgres implements Store.
type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate applies any embedded migrations not yet recorded in schema_migrations.
// An advisory lock keeps two instances starting at once from racing.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	const lockID = 7_452_019
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockID); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockID) //nolint:errcheck

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}

	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)

	for _, f := range files {
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, f).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		sql, err := migrations.ReadFile(f)
		if err != nil {
			return err
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			tx.Rollback(ctx) //nolint:errcheck
			return fmt.Errorf("migration %s: %w", f, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, f); err != nil {
			tx.Rollback(ctx) //nolint:errcheck
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

// Pool exposes the connection pool, for tests.
func (p *Postgres) Pool() *pgxpool.Pool { return p.pool }
