// Package api serves the website's JSON endpoints and the admin panel API.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/ai"
	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Config controls optional behaviour of the API.
type Config struct {
	// TrustProxy makes rate limiting key on the last X-Forwarded-For hop
	// (set by Nginx/Caddy) instead of the TCP peer.
	TrustProxy bool
	// CookieSecure marks the admin session cookie HTTPS-only. Turn it on as
	// soon as the site is served over HTTPS.
	CookieSecure bool
	// SessionTTL is how long an admin stays logged in. Default 7 days.
	SessionTTL time.Duration
	// RateLimit is how many public form submissions one client may make per RateWindow.
	RateLimit  int
	RateWindow time.Duration

	// UploadDir is where uploaded images are stored. Empty disables uploads.
	UploadDir string
	// FilesDir holds the admin file store (any file, private to admins).
	// Empty disables it.
	FilesDir string
	// DocsDir holds students' application documents (passports, statements…).
	// Private: only served through the documents API. Empty disables uploads.
	DocsDir string
	// RevalidateURL is called (with RevalidateSecret) after website content
	// changes, so the Next.js site re-renders. Empty disables it.
	RevalidateURL    string
	RevalidateSecret string
	// PublicURL is the site's address, used in notification emails.
	PublicURL string
	// Mailer sends enquiry notifications. Nil disables email.
	Mailer notify.Mailer
	// Pusher sends browser push notifications. Nil disables them.
	Pusher notify.Pusher
	// SMS sends text messages to students. Nil or unconfigured queues them.
	SMS notify.SMSSender
	// InternalSecret authenticates the website's server-to-server calls
	// (Google sign-in). Empty disables those routes.
	InternalSecret string
	// AI answers the counsellor chat and scores interview practice. Nil disables both.
	AI *ai.Client
	// AIModel is shown in the admin panel.
	AIModel string
	// GeoIPURL is the ip-api.com style batch endpoint used to look up visitor
	// locations. Empty disables lookups.
	GeoIPURL string
}

type Server struct {
	store        store.Store
	cfg          Config
	log          *slog.Logger
	formLimiter  *limiter
	loginLimiter *limiter
	pushLimiter  *limiter
	chatLimiter  *limiter
	trackLimiter *limiter
	ieltsLimiter *limiter
	quoteLimiter *limiter // shared quote links, per IP
	// replies to one quote link, keyed by token
	quoteReplyLimiter *limiter
	docUploadLimiter  *limiter
	checkinLimiter    *limiter
	ieltsDrafts       sync.Map // admin AI draft jobs, by id
	mailer            notify.Mailer
	analytics         *analytics
}

func New(s store.Store, cfg Config, log *slog.Logger) *Server {
	if cfg.RateLimit <= 0 {
		cfg.RateLimit = 10
	}
	if cfg.RateWindow <= 0 {
		cfg.RateWindow = 10 * time.Minute
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 7 * 24 * time.Hour
	}
	return &Server{
		store:             s,
		cfg:               cfg,
		log:               log,
		formLimiter:       newLimiter(cfg.RateLimit, cfg.RateWindow),
		loginLimiter:      newLimiter(10, 15*time.Minute),
		pushLimiter:       newLimiter(20, 10*time.Minute),
		chatLimiter:       newLimiter(20, 5*time.Minute),
		trackLimiter:      newLimiter(60, time.Minute),
		ieltsLimiter:      newLimiter(60, time.Minute),
		quoteLimiter:      newLimiter(60, time.Minute),
		quoteReplyLimiter: newLimiter(5, time.Hour),
		docUploadLimiter:  newLimiter(30, time.Hour),
		// The office wifi is one address for every visitor, so allow a busy morning.
		checkinLimiter: newLimiter(60, 10*time.Minute),
		analytics:      &analytics{online: map[string]onlineVisitor{}},
		mailer:         cfg.Mailer,
	}
}

// Handler returns the HTTP routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /api/enquiries", s.rateLimited(s.formLimiter, s.createEnquiry))
	mux.HandleFunc("GET /api/forms/{slug}", s.publicGetForm)
	mux.HandleFunc("POST /api/forms/{slug}/submit", s.rateLimited(s.formLimiter, s.submitForm))
	mux.HandleFunc("GET /api/quotes/{token}", s.rateLimited(s.quoteLimiter, s.publicQuote))
	mux.HandleFunc("POST /api/quotes/{token}/respond", s.sameOrigin(s.rateLimited(s.formLimiter, s.respondQuote)))
	mux.HandleFunc("POST /api/visa-check", s.rateLimited(s.formLimiter, s.visaCheck))
	mux.HandleFunc("POST /api/newsletter", s.rateLimited(s.formLimiter, s.subscribe))
	mux.HandleFunc("GET /api/unsubscribe/{token}", s.rateLimited(s.quoteLimiter, s.unsubscribeInfo))
	mux.HandleFunc("POST /api/unsubscribe/{token}", s.rateLimited(s.quoteLimiter, s.unsubscribe))
	mux.HandleFunc("GET /api/check-in/{key}", s.rateLimited(s.checkinLimiter, s.publicCheckinForm))
	mux.HandleFunc("POST /api/check-in/{key}", s.sameOrigin(s.rateLimited(s.checkinLimiter, s.publicCheckin)))
	mux.HandleFunc("GET /api/check-in/status/{token}", s.rateLimited(s.quoteLimiter, s.publicVisitStatus))
	mux.HandleFunc("GET /api/content", s.publicContent)
	mux.HandleFunc("GET /api/pages/{slug}", s.publicPage)
	mux.HandleFunc("GET /api/uploads/{name}", s.serveUpload)
	mux.HandleFunc("POST /api/track", s.sameOrigin(s.rateLimited(s.trackLimiter, s.track)))
	mux.HandleFunc("POST /api/push/subscribe", s.rateLimited(s.pushLimiter, s.pushSubscribe))
	mux.HandleFunc("POST /api/push/unsubscribe", s.rateLimited(s.pushLimiter, s.pushUnsubscribe))

	// Server-to-server, from the website only
	mux.HandleFunc("POST /api/internal/google-session", s.internalOnly(s.googleSession))
	mux.HandleFunc("POST /api/internal/student-session", s.internalOnly(s.studentSession))

	// Guides and the AI counsellor
	mux.HandleFunc("GET /api/guides/{slug}", s.publicGuide)
	mux.HandleFunc("GET /api/blog", s.publicBlogPosts)
	mux.HandleFunc("GET /api/blog/{slug}", s.publicBlogPost)
	mux.HandleFunc("POST /api/chat", s.sameOrigin(s.rateLimited(s.chatLimiter, s.chat)))
	mux.HandleFunc("GET /api/chat/{id}", s.chatHistoryHandler)

	// Student portal
	mux.HandleFunc("POST /api/student/signup", s.sameOrigin(s.rateLimited(s.formLimiter, s.studentSignup)))
	mux.HandleFunc("POST /api/student/verify", s.sameOrigin(s.rateLimited(s.loginLimiter, s.studentVerify)))
	mux.HandleFunc("POST /api/student/login", s.sameOrigin(s.rateLimited(s.loginLimiter, s.studentPasswordLogin)))
	mux.HandleFunc("POST /api/student/forgot", s.sameOrigin(s.rateLimited(s.formLimiter, s.studentForgot)))
	mux.HandleFunc("POST /api/student/reset", s.sameOrigin(s.rateLimited(s.loginLimiter, s.studentReset)))
	mux.HandleFunc("GET /api/student/me", s.requireStudentAny(s.studentMe))
	mux.HandleFunc("PUT /api/student/me", s.requireStudentAny(s.updateStudentProfile))
	mux.HandleFunc("DELETE /api/student/me", s.requireStudentAny(s.deleteStudentSelf))
	mux.HandleFunc("PUT /api/student/phone", s.requireStudentAny(s.setStudentPhone))
	mux.HandleFunc("POST /api/student/logout", s.sameOrigin(s.studentLogout))
	mux.HandleFunc("GET /api/student/enquiries", s.requireStudent(s.studentEnquiries))
	mux.HandleFunc("GET /api/student/plans", s.requireStudent(s.studentPlans))
	mux.HandleFunc("GET /api/student/quotes", s.requireStudent(s.studentQuotes))
	mux.HandleFunc("GET /api/student/documents", s.requireStudent(s.studentDocuments))
	mux.HandleFunc("POST /api/student/documents", s.requireStudent(s.studentUploadDocument))
	mux.HandleFunc("GET /api/student/documents/{id}", s.requireStudent(s.studentDownloadDocument))
	mux.HandleFunc("DELETE /api/student/documents/{id}", s.requireStudent(s.studentDeleteDocument))
	mux.HandleFunc("GET /api/student/visa", s.requireStudent(s.studentVisa))
	mux.HandleFunc("GET /api/student/visa/appointments/{id}/ics", s.requireStudent(s.studentAppointmentICS))
	mux.HandleFunc("GET /api/student/departures", s.requireStudent(s.studentDepartures))
	mux.HandleFunc("PUT /api/student/departures/{id}", s.requireStudent(s.studentUpdateDeparture))
	mux.HandleFunc("PUT /api/student/departures/{id}/tasks/{key}", s.requireStudent(s.studentTickTask))
	mux.HandleFunc("GET /api/student/checklist", s.requireStudent(s.studentChecklist))
	mux.HandleFunc("PUT /api/student/checklist", s.requireStudent(s.setStudentChecklist))
	mux.HandleFunc("GET /api/student/practice/options", s.requireStudent(s.practiceOptions))
	mux.HandleFunc("GET /api/student/practice", s.requireStudent(s.listPractice))
	mux.HandleFunc("POST /api/student/practice", s.requireStudent(s.startPractice))
	mux.HandleFunc("GET /api/student/practice/{id}", s.requireStudent(s.getPractice))
	mux.HandleFunc("PUT /api/student/practice/{id}/answers", s.requireStudent(s.savePracticeAnswers))
	mux.HandleFunc("POST /api/student/practice/{id}/finish", s.requireStudent(s.finishPractice))
	mux.HandleFunc("GET /api/student/progress", s.requireStudent(s.studentProgress))

	// Admin: authentication
	mux.HandleFunc("POST /api/admin/auth/login", s.sameOrigin(s.rateLimited(s.loginLimiter, s.login)))
	mux.HandleFunc("POST /api/admin/auth/logout", s.sameOrigin(s.logout))
	mux.HandleFunc("GET /api/admin/auth/me", s.need("", s.me))
	mux.HandleFunc("POST /api/admin/auth/password", s.need("", s.changePassword))
	mux.HandleFunc("PUT /api/admin/auth/weekly-summary", s.need("reports.view", s.setWeeklySummary))
	mux.HandleFunc("GET /api/admin/reports", s.need("reports.view", s.report))
	mux.HandleFunc("GET /api/admin/reports/weekly", s.need("reports.view", s.previewWeekly))
	mux.HandleFunc("POST /api/admin/reports/weekly/send", s.need("reports.view", s.sendWeeklyToMe))

	// Admin: data
	mux.HandleFunc("GET /api/admin/stats", s.need("", s.stats))
	s.analyticsRoutes(mux)
	s.courseRoutes(mux)
	s.universityRoutes(mux)
	s.academicRoutes(mux)
	s.ieltsRoutes(mux)
	s.filesRoutes(mux)
	mux.HandleFunc("GET /api/admin/enquiries", s.need("enquiries.manage", s.listEnquiries))
	mux.HandleFunc("GET /api/admin/enquiries/export", s.need("enquiries.manage", s.exportEnquiries))
	mux.HandleFunc("GET /api/admin/enquiries/{id}", s.need("enquiries.manage", s.getEnquiry))
	mux.HandleFunc("PATCH /api/admin/enquiries/{id}", s.need("enquiries.manage", s.updateEnquiry))
	mux.HandleFunc("DELETE /api/admin/enquiries/{id}", s.need("enquiries.manage", s.deleteEnquiry))
	mux.HandleFunc("GET /api/admin/forms", s.need("enquiries.manage", s.listForms))
	mux.HandleFunc("POST /api/admin/forms", s.need("enquiries.manage", s.saveForm))
	mux.HandleFunc("GET /api/admin/forms/{id}", s.need("enquiries.manage", s.getForm))
	mux.HandleFunc("PUT /api/admin/forms/{id}", s.need("enquiries.manage", s.saveForm))
	mux.HandleFunc("DELETE /api/admin/forms/{id}", s.need("enquiries.manage", s.deleteForm))
	mux.HandleFunc("POST /api/admin/forms/{id}/duplicate", s.need("enquiries.manage", s.duplicateForm))
	mux.HandleFunc("GET /api/admin/services", s.need("enquiries.manage", s.listServices))
	mux.HandleFunc("POST /api/admin/services", s.need("settings.manage", s.saveService))
	mux.HandleFunc("PUT /api/admin/services/{id}", s.need("settings.manage", s.saveService))
	mux.HandleFunc("GET /api/admin/owners", s.need("enquiries.manage|departures.manage", s.listOwners))
	mux.HandleFunc("GET /api/admin/enquiries/{id}/person", s.need("enquiries.manage", s.enquiryPerson))
	mux.HandleFunc("DELETE /api/admin/enquiries/{id}/person", s.need("staff.manage", s.deletePerson))
	mux.HandleFunc("GET /api/admin/interests", s.need("enquiries.manage", s.listInterests))
	mux.HandleFunc("GET /api/admin/interests/export", s.need("enquiries.manage", s.exportInterests))
	mux.HandleFunc("GET /api/admin/interests/stats", s.need("enquiries.manage", s.interestStats))
	mux.HandleFunc("POST /api/admin/interests", s.need("enquiries.manage", s.createInterest))
	mux.HandleFunc("POST /api/admin/interests/bulk", s.need("enquiries.manage", s.bulkInterests))
	mux.HandleFunc("PATCH /api/admin/interests/{id}", s.need("enquiries.manage", s.updateInterest))
	mux.HandleFunc("DELETE /api/admin/interests/{id}", s.need("enquiries.manage", s.deleteInterest))
	mux.HandleFunc("GET /api/admin/interests/{id}/events", s.need("enquiries.manage", s.interestEvents))
	mux.HandleFunc("POST /api/admin/interests/{id}/convert", s.need("applications.manage", s.convertInterest))
	mux.HandleFunc("GET /api/admin/applications", s.need("applications.manage", s.listApplications))
	mux.HandleFunc("GET /api/admin/applications/{id}", s.need("applications.manage", s.getApplication))
	mux.HandleFunc("PATCH /api/admin/applications/{id}", s.need("applications.manage", s.updateApplication))
	mux.HandleFunc("GET /api/admin/exchange-rates", s.need("quotations.manage|settings.manage", s.listRates))
	mux.HandleFunc("PUT /api/admin/exchange-rates", s.need("settings.manage", s.saveRates))
	mux.HandleFunc("GET /api/admin/quote-templates", s.need("quotations.manage|settings.manage", s.listQuoteTemplates))
	mux.HandleFunc("POST /api/admin/quote-templates", s.need("settings.manage", s.saveQuoteTemplate))
	mux.HandleFunc("PUT /api/admin/quote-templates/{id}", s.need("settings.manage", s.saveQuoteTemplate))
	mux.HandleFunc("DELETE /api/admin/quote-templates/{id}", s.need("settings.manage", s.deleteQuoteTemplate))
	mux.HandleFunc("GET /api/admin/quotations", s.need("quotations.manage", s.listQuotations))
	mux.HandleFunc("GET /api/admin/quotations/export", s.need("quotations.manage", s.exportQuotations))
	mux.HandleFunc("GET /api/admin/quotations/stats", s.need("quotations.manage", s.quoteStats))
	mux.HandleFunc("POST /api/admin/quotations", s.need("quotations.manage", s.createQuotation))
	mux.HandleFunc("GET /api/admin/quotations/{id}", s.need("quotations.manage", s.getQuotation))
	mux.HandleFunc("GET /api/admin/quotations/{id}/preview", s.need("quotations.manage", s.previewQuotation))
	mux.HandleFunc("PUT /api/admin/quotations/{id}", s.need("quotations.manage", s.updateQuotation))
	mux.HandleFunc("DELETE /api/admin/quotations/{id}", s.need("quotations.manage", s.deleteQuotation))
	mux.HandleFunc("POST /api/admin/quotations/{id}/send", s.need("quotations.manage", s.sendQuotation))
	mux.HandleFunc("POST /api/admin/quotations/{id}/revise", s.need("quotations.manage", s.reviseQuotation))
	mux.HandleFunc("POST /api/admin/quotations/{id}/revoke", s.need("quotations.manage", s.revokeQuotation))
	mux.HandleFunc("POST /api/admin/quotations/{id}/handled", s.need("quotations.manage", s.handledQuotation))
	mux.HandleFunc("GET /api/admin/document-types", s.need("documents.view|settings.manage", s.listDocumentTypes))
	mux.HandleFunc("POST /api/admin/document-types", s.need("settings.manage", s.saveDocumentType))
	mux.HandleFunc("PUT /api/admin/document-types/{id}", s.need("settings.manage", s.saveDocumentType))
	mux.HandleFunc("GET /api/admin/document-checklists", s.need("documents.view|settings.manage", s.listDocumentChecklists))
	mux.HandleFunc("POST /api/admin/document-checklists", s.need("settings.manage", s.saveDocumentChecklist))
	mux.HandleFunc("PUT /api/admin/document-checklists/{id}", s.need("settings.manage", s.saveDocumentChecklist))
	mux.HandleFunc("DELETE /api/admin/document-checklists/{id}", s.need("settings.manage", s.deleteDocumentChecklist))
	mux.HandleFunc("GET /api/admin/applications/{id}/documents", s.need("documents.view|applications.manage", s.applicationDocuments))
	mux.HandleFunc("POST /api/admin/applications/{id}/documents", s.need("documents.manage", s.uploadApplicationDocument))
	mux.HandleFunc("PUT /api/admin/applications/{id}/documents/{type}", s.need("documents.manage", s.reviewApplicationDocument))
	mux.HandleFunc("GET /api/admin/documents/review-count", s.need("documents.view", s.documentsToReview))
	mux.HandleFunc("GET /api/admin/documents/{id}", s.need("documents.view", s.downloadDocument))
	mux.HandleFunc("DELETE /api/admin/documents/{id}", s.need("documents.manage", s.deleteDocument))
	// Visa stage
	mux.HandleFunc("GET /api/admin/applications/{id}/visa", s.need("visas.manage", s.applicationVisa))
	mux.HandleFunc("POST /api/admin/applications/{id}/visa", s.need("visas.manage", s.startVisa))
	mux.HandleFunc("PUT /api/admin/visas/{id}", s.need("visas.manage", s.updateVisa))
	mux.HandleFunc("POST /api/admin/visas/{id}/appointments", s.need("visas.manage", s.addVisaAppointment))
	mux.HandleFunc("PUT /api/admin/visa-appointments/{id}", s.need("visas.manage", s.updateVisaAppointment))
	mux.HandleFunc("DELETE /api/admin/visa-appointments/{id}", s.need("visas.manage", s.deleteVisaAppointment))
	mux.HandleFunc("POST /api/admin/visas/{id}/requests", s.need("visas.manage", s.addVisaRequest))
	mux.HandleFunc("PUT /api/admin/visa-requests/{id}", s.need("visas.manage", s.updateVisaRequest))
	mux.HandleFunc("POST /api/admin/visas/{id}/decision", s.need("visas.manage", s.recordVisaDecision))
	mux.HandleFunc("GET /api/admin/visa/week", s.need("visas.view|visas.manage", s.visaWeek))
	mux.HandleFunc("GET /api/admin/visa-waits", s.need("visas.manage|settings.manage", s.listVisaWaits))
	mux.HandleFunc("PUT /api/admin/visa-waits", s.need("settings.manage", s.saveVisaWaits))
	// Office check-in
	mux.HandleFunc("GET /api/admin/check-ins", s.need("checkins.manage", s.listCheckins))
	mux.HandleFunc("POST /api/admin/check-ins", s.need("checkins.manage", s.deskCheckin))
	mux.HandleFunc("GET /api/admin/check-ins/stats", s.need("checkins.manage", s.checkinStats))
	mux.HandleFunc("GET /api/admin/check-ins/setup", s.need("checkins.manage|checkins.setup", s.getCheckinSetup))
	mux.HandleFunc("PUT /api/admin/check-ins/setup", s.need("checkins.setup", s.saveCheckinSetup))
	mux.HandleFunc("POST /api/admin/check-ins/{id}", s.need("checkins.manage", s.updateCheckin))

	// Email and SMS to students
	mux.HandleFunc("GET /api/admin/message-templates", s.need("messages.send|messages.templates", s.listTemplates))
	mux.HandleFunc("POST /api/admin/message-templates", s.need("messages.templates", s.saveTemplate))
	mux.HandleFunc("PUT /api/admin/message-templates/{id}", s.need("messages.templates", s.saveTemplate))
	mux.HandleFunc("GET /api/admin/messages", s.need("messages.send", s.listMessages))
	mux.HandleFunc("POST /api/admin/messages/preview", s.need("messages.send", s.previewMessage))
	mux.HandleFunc("POST /api/admin/messages/{id}/{action}", s.need("messages.send", s.messageAction))
	mux.HandleFunc("POST /api/admin/enquiries/{id}/messages", s.need("messages.send", s.sendEnquiryMessage))

	// Campaigns
	mux.HandleFunc("GET /api/admin/campaigns", s.need("campaigns.manage", s.listCampaigns))
	mux.HandleFunc("GET /api/admin/campaigns/options", s.need("campaigns.manage", s.campaignOptions))
	mux.HandleFunc("POST /api/admin/campaigns", s.need("campaigns.manage", s.saveCampaign))
	mux.HandleFunc("POST /api/admin/campaigns/audience", s.need("campaigns.manage", s.campaignAudience))
	mux.HandleFunc("GET /api/admin/campaigns/{id}", s.need("campaigns.manage", s.getCampaign))
	mux.HandleFunc("PUT /api/admin/campaigns/{id}", s.need("campaigns.manage", s.saveCampaign))
	mux.HandleFunc("DELETE /api/admin/campaigns/{id}", s.need("campaigns.manage", s.deleteCampaign))
	mux.HandleFunc("GET /api/admin/campaigns/{id}/recipients", s.need("campaigns.manage", s.listCampaignRecipients))
	mux.HandleFunc("POST /api/admin/campaigns/{id}/test", s.need("campaigns.manage", s.testCampaign))
	mux.HandleFunc("POST /api/admin/campaigns/{id}/send", s.need("campaigns.manage", s.sendCampaign))
	mux.HandleFunc("POST /api/admin/campaigns/{id}/{action}", s.need("campaigns.manage", s.campaignAction))
	mux.HandleFunc("GET /api/admin/automations", s.need("automations.manage", s.listAutomations))
	mux.HandleFunc("POST /api/admin/automations", s.need("automations.manage", s.saveAutomation))
	mux.HandleFunc("POST /api/admin/automations/preview", s.need("automations.manage", s.previewAutomation))
	mux.HandleFunc("GET /api/admin/automations/{id}", s.need("automations.manage", s.getAutomation))
	mux.HandleFunc("PUT /api/admin/automations/{id}", s.need("automations.manage", s.saveAutomation))
	mux.HandleFunc("DELETE /api/admin/automations/{id}", s.need("automations.manage", s.deleteAutomation))
	mux.HandleFunc("PUT /api/admin/automations/{id}/enabled", s.need("automations.manage", s.setAutomationEnabled))
	mux.HandleFunc("GET /api/admin/opt-outs", s.need("campaigns.manage|messages.send", s.listOptOuts))
	mux.HandleFunc("POST /api/admin/opt-outs", s.need("campaigns.manage|messages.send", s.addOptOut))
	mux.HandleFunc("DELETE /api/admin/opt-outs/{id}", s.need("campaigns.manage", s.deleteOptOut))
	// Tasks
	mux.HandleFunc("GET /api/admin/tasks", s.need("tasks.use|tasks.all", s.listTasks))
	mux.HandleFunc("POST /api/admin/tasks", s.need("tasks.use|tasks.all", s.createTask))
	mux.HandleFunc("GET /api/admin/tasks/summary", s.need("tasks.use|tasks.all", s.taskSummary))
	mux.HandleFunc("GET /api/admin/tasks/{id}", s.need("tasks.use|tasks.all", s.getTask))
	mux.HandleFunc("PATCH /api/admin/tasks/{id}", s.need("tasks.use|tasks.all", s.updateTask))
	mux.HandleFunc("POST /api/admin/tasks/{id}/status", s.need("tasks.use|tasks.all", s.setTaskStatus))
	mux.HandleFunc("POST /api/admin/tasks/{id}/comments", s.need("tasks.use|tasks.all", s.addTaskComment))
	mux.HandleFunc("DELETE /api/admin/tasks/{id}/comments/{cid}", s.need("tasks.use|tasks.all", s.deleteTaskComment))
	// Partners and invoicing
	mux.HandleFunc("GET /api/admin/partners", s.need("partners.view|partners.manage|invoices.manage", s.listPartners))
	mux.HandleFunc("POST /api/admin/partners", s.need("partners.manage", s.savePartner))
	mux.HandleFunc("GET /api/admin/partners/{id}", s.need("partners.view|partners.manage|invoices.manage", s.getPartner))
	mux.HandleFunc("PUT /api/admin/partners/{id}", s.need("partners.manage", s.savePartner))
	mux.HandleFunc("POST /api/admin/partners/{id}/commissions", s.need("partners.manage", s.savePartnerCommission))
	mux.HandleFunc("PUT /api/admin/partners/{id}/commissions/{cid}", s.need("partners.manage", s.savePartnerCommission))
	mux.HandleFunc("DELETE /api/admin/partners/{id}/commissions/{cid}", s.need("partners.manage", s.deletePartnerCommission))
	mux.HandleFunc("GET /api/admin/applications/{id}/money", s.need("applications.manage", s.applicationMoney))
	mux.HandleFunc("PUT /api/admin/applications/{id}/money", s.need("applications.manage", s.updateApplicationMoney))
	mux.HandleFunc("POST /api/admin/applications/{id}/schedules", s.need("invoices.manage", s.addInvoiceSchedule))
	mux.HandleFunc("DELETE /api/admin/applications/{id}/schedules/{sid}", s.need("invoices.manage", s.deleteInvoiceSchedule))
	mux.HandleFunc("GET /api/admin/invoices", s.need("invoices.manage", s.listInvoices))
	mux.HandleFunc("POST /api/admin/invoices", s.need("invoices.manage", s.createInvoice))
	mux.HandleFunc("GET /api/admin/invoices/stats", s.need("invoices.manage", s.invoiceStats))
	mux.HandleFunc("POST /api/admin/invoices/from-due", s.need("invoices.manage", s.draftFromDue))
	mux.HandleFunc("GET /api/admin/invoices/{id}", s.need("invoices.manage", s.getInvoice))
	mux.HandleFunc("PUT /api/admin/invoices/{id}", s.need("invoices.manage", s.updateInvoice))
	mux.HandleFunc("DELETE /api/admin/invoices/{id}", s.need("invoices.manage", s.deleteInvoice))
	mux.HandleFunc("POST /api/admin/invoices/{id}/issue", s.need("invoices.manage", s.issueInvoice))
	mux.HandleFunc("POST /api/admin/invoices/{id}/payments", s.need("invoices.manage", s.addInvoicePayment))
	mux.HandleFunc("DELETE /api/admin/invoices/{id}/payments/{pid}", s.need("invoices.manage", s.deleteInvoicePayment))
	mux.HandleFunc("POST /api/admin/invoices/{id}/void", s.need("invoices.manage", s.voidInvoice))
	mux.HandleFunc("POST /api/admin/invoices/{id}/email", s.need("invoices.manage", s.emailInvoice))
	mux.HandleFunc("GET /api/admin/invoicing-settings", s.need("invoices.manage|settings.manage", s.getInvoicingSettings))
	mux.HandleFunc("PUT /api/admin/invoicing-settings", s.need("invoices.manage|settings.manage", s.saveInvoicingSettings))
	mux.HandleFunc("GET /api/admin/departures", s.need("departures.manage|enquiries.manage", s.listDepartures))
	mux.HandleFunc("GET /api/admin/departures/export", s.need("departures.manage", s.exportDepartures))
	mux.HandleFunc("GET /api/admin/departures/{id}", s.need("departures.manage|enquiries.manage", s.getDeparture))
	mux.HandleFunc("PATCH /api/admin/departures/{id}", s.need("departures.manage", s.updateDeparture))
	mux.HandleFunc("PUT /api/admin/departures/{id}/tasks/{key}", s.need("departures.manage", s.tickDepartureTask))
	mux.HandleFunc("GET /api/admin/departures/{id}/events", s.need("departures.manage|enquiries.manage", s.departureEvents))
	mux.HandleFunc("GET /api/admin/applications/{id}/departure", s.need("departures.manage|applications.manage|enquiries.manage", s.applicationDeparture))
	mux.HandleFunc("POST /api/admin/applications/{id}/departure", s.need("departures.manage", s.applicationDeparture))
	mux.HandleFunc("GET /api/admin/departure-tasks", s.need("departures.manage|settings.manage", s.listDepartureTasks))
	mux.HandleFunc("POST /api/admin/departure-tasks", s.need("settings.manage", s.saveDepartureTask))
	mux.HandleFunc("PUT /api/admin/departure-tasks/{id}", s.need("settings.manage", s.saveDepartureTask))
	mux.HandleFunc("GET /api/admin/country-guides", s.need("departures.manage|content.manage", s.listGuideCountries))
	mux.HandleFunc("GET /api/admin/country-guides/{country}", s.need("departures.manage|content.manage", s.getCountryGuide))
	mux.HandleFunc("PUT /api/admin/country-guides/{country}/{section}", s.need("content.manage", s.saveGuideSection))
	mux.HandleFunc("GET /api/admin/briefings", s.need("departures.manage", s.listBriefings))
	mux.HandleFunc("POST /api/admin/briefings", s.need("departures.manage", s.saveBriefing))
	mux.HandleFunc("GET /api/admin/briefings/{id}", s.need("departures.manage", s.getBriefing))
	mux.HandleFunc("PUT /api/admin/briefings/{id}", s.need("departures.manage", s.saveBriefing))
	mux.HandleFunc("DELETE /api/admin/briefings/{id}", s.need("departures.manage", s.deleteBriefing))
	mux.HandleFunc("POST /api/admin/briefings/{id}/invite", s.need("departures.manage", s.inviteToBriefing))
	mux.HandleFunc("GET /api/admin/subscribers", s.need("subscribers.manage", s.listSubscribers))
	mux.HandleFunc("GET /api/admin/subscribers/export", s.need("subscribers.manage", s.exportSubscribers))
	mux.HandleFunc("DELETE /api/admin/subscribers/{id}", s.need("subscribers.manage", s.deleteSubscriber))
	mux.HandleFunc("GET /api/admin/users", s.need("staff.manage", s.listUsers))
	mux.HandleFunc("POST /api/admin/users", s.need("staff.manage", s.createUser))
	mux.HandleFunc("DELETE /api/admin/users/{id}", s.need("staff.manage", s.deleteUser))
	mux.HandleFunc("POST /api/admin/users/{id}/password", s.need("staff.manage", s.setUserPassword))
	mux.HandleFunc("PUT /api/admin/users/{id}/role", s.need("staff.manage", s.setUserRole))
	mux.HandleFunc("GET /api/admin/roles", s.need("staff.manage", s.listRoles))
	mux.HandleFunc("POST /api/admin/roles", s.need("staff.manage", s.saveRole))
	mux.HandleFunc("PUT /api/admin/roles/{id}", s.need("staff.manage", s.saveRole))
	mux.HandleFunc("DELETE /api/admin/roles/{id}", s.need("staff.manage", s.deleteRole))

	// Admin: website content
	mux.HandleFunc("GET /api/admin/settings", s.need("settings.manage", s.getSettings))
	mux.HandleFunc("PUT /api/admin/settings", s.need("settings.manage", s.saveSettings))
	mux.HandleFunc("POST /api/admin/settings/test-email", s.need("settings.manage", s.testEmail))
	mux.HandleFunc("GET /api/admin/students", s.need("content.manage", s.listStudents))
	mux.HandleFunc("POST /api/admin/students", s.need("content.manage", s.createStudent))
	mux.HandleFunc("POST /api/admin/students/reorder", s.need("content.manage", s.reorderStudents))
	mux.HandleFunc("PUT /api/admin/students/{id}", s.need("content.manage", s.updateStudent))
	mux.HandleFunc("DELETE /api/admin/students/{id}", s.need("content.manage", s.deleteStudent))
	mux.HandleFunc("POST /api/admin/uploads", s.need("content.manage", s.upload))
	mux.HandleFunc("GET /api/admin/pages", s.need("content.manage", s.listPages))
	mux.HandleFunc("GET /api/admin/pages/{slug}", s.need("content.manage", s.getPage))
	mux.HandleFunc("PUT /api/admin/pages/{slug}", s.need("content.manage", s.updatePage))
	mux.HandleFunc("GET /api/admin/tools", s.need("content.manage", s.getTools))
	mux.HandleFunc("PUT /api/admin/tools", s.need("content.manage", s.saveTools))
	mux.HandleFunc("GET /api/admin/ai", s.need("settings.manage", s.getAI))
	mux.HandleFunc("PUT /api/admin/ai", s.need("settings.manage", s.saveAI))
	mux.HandleFunc("GET /api/admin/questions", s.need("questions.manage", s.adminQuestions))
	mux.HandleFunc("POST /api/admin/questions", s.need("questions.manage", s.createQuestion))
	mux.HandleFunc("PUT /api/admin/questions/{id}", s.need("questions.manage", s.updateQuestion))
	mux.HandleFunc("DELETE /api/admin/questions/{id}", s.need("questions.manage", s.deleteQuestion))
	mux.HandleFunc("GET /api/admin/student-accounts", s.need("students.view", s.adminStudentAccounts))
	mux.HandleFunc("GET /api/admin/student-accounts/{id}", s.need("students.view", s.adminStudentAccount))
	mux.HandleFunc("DELETE /api/admin/student-accounts/{id}", s.need("students.manage", s.adminDeleteStudentAccount))
	mux.HandleFunc("POST /api/admin/student-accounts/{id}/password", s.need("students.manage", s.adminSetStudentPassword))
	mux.HandleFunc("POST /api/admin/student-accounts/{id}/impersonate", s.need("students.impersonate", s.adminImpersonateStudent))
	mux.HandleFunc("GET /api/admin/chats", s.need("chats.view", s.adminChats))
	mux.HandleFunc("GET /api/admin/chats/{id}", s.need("chats.view", s.adminChat))
	mux.HandleFunc("GET /api/admin/guides", s.need("content.manage", s.adminGuides))
	mux.HandleFunc("POST /api/admin/guides", s.need("content.manage", s.createGuide))
	mux.HandleFunc("GET /api/admin/guides/{slug}", s.need("content.manage", s.adminGuide))
	mux.HandleFunc("PUT /api/admin/guides/{slug}", s.need("content.manage", s.updateGuide))
	mux.HandleFunc("DELETE /api/admin/guides/{slug}", s.need("content.manage", s.deleteGuide))
	mux.HandleFunc("GET /api/admin/blog", s.need("content.manage", s.adminBlogPosts))
	mux.HandleFunc("POST /api/admin/blog", s.need("content.manage", s.saveBlogPost))
	mux.HandleFunc("GET /api/admin/blog/{id}", s.need("content.manage", s.adminBlogPost))
	mux.HandleFunc("PUT /api/admin/blog/{id}", s.need("content.manage", s.saveBlogPost))
	mux.HandleFunc("DELETE /api/admin/blog/{id}", s.need("content.manage", s.deleteBlogPost))
	mux.HandleFunc("GET /api/admin/push", s.need("notifications.send", s.adminPush))
	mux.HandleFunc("POST /api/admin/push/send", s.need("notifications.send", s.sendPush))

	return s.recoverer(mux)
}

// ---------- Middleware ----------

func (s *Server) rateLimited(l *limiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(s.clientIP(r), time.Now()) {
			w.Header().Set("Retry-After", strconv.Itoa(int(l.window.Seconds())))
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Too many attempts. Please try again in a few minutes."})
			return
		}
		next(w, r)
	}
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.log.Error("panic", "err", v, "path", r.URL.Path)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Something went wrong. Please try again."})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// clientIP is the visitor's address: Cloudflare's CF-Connecting-IP when the
// request came through Cloudflare, otherwise the proxy's or TCP peer.
func (s *Server) clientIP(r *http.Request) string {
	if s.fromCloudflare(r) {
		if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))); ip != nil {
			return ip.String()
		}
	}
	return s.peerIP(r)
}

// peerIP is the address that connected to us (through Nginx when TrustProxy).
func (s *Server) peerIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---------- Helpers ----------

func (s *Server) serverError(w http.ResponseWriter, op string, err error) {
	s.log.Error(op, "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Something went wrong on our side. Please try again."})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeJSONMax(w, r, dst, 16<<10)
}

func decodeJSONMax(w http.ResponseWriter, r *http.Request, dst any, max int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		msg := "Invalid request."
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			msg = "Request is too large."
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func fieldErrors(w http.ResponseWriter, fields map[string]string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Please correct the highlighted fields.", "fields": fields})
}

// page reads 1-based ?page= and ?pageSize= (default 20, max 100).
func page(r *http.Request) (pageNum, size, offset int) {
	pageNum, _ = strconv.Atoi(r.URL.Query().Get("page"))
	size, _ = strconv.Atoi(r.URL.Query().Get("pageSize"))
	if pageNum < 1 {
		pageNum = 1
	}
	if size < 1 {
		size = 20
	}
	size = min(size, 100)
	return pageNum, size, (pageNum - 1) * size
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found."})
		return 0, false
	}
	return id, true
}

// limiter is a fixed-window, per-key request counter kept in memory.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]*bucket
}

type bucket struct {
	count int
	reset time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string]*bucket{}}
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) > 10_000 { // drop expired buckets so memory stays bounded
		for k, b := range l.hits {
			if now.After(b.reset) {
				delete(l.hits, k)
			}
		}
	}
	b, ok := l.hits[key]
	if !ok || now.After(b.reset) {
		l.hits[key] = &bucket{count: 1, reset: now.Add(l.window)}
		return true
	}
	if b.count >= l.max {
		return false
	}
	b.count++
	return true
}
