import type { Settings } from "./content";

// Client for the Go admin API. All requests are same-origin; the session lives
// in an HttpOnly cookie scoped to /api/admin.

export type AdminUser = {
  id: number;
  email: string;
  name: string;
  createdAt: string;
  lastLoginAt: string | null;
  roleId: number;
  role: string;
  permissions: string[];
  mustChangePassword: boolean;
  weeklySummary: boolean;
};

export type Permission = { key: string; label: string; description: string; group: string };

export type Role = {
  id: number;
  name: string;
  description: string;
  permissions: string[];
  builtIn: boolean;
  users: number;
  updatedAt: string;
};

/** can reports whether the user's role grants perm; "a|b" means either. */
export function can(user: Pick<AdminUser, "permissions"> | null | undefined, perm: string): boolean {
  if (!perm) return true;
  const have = user?.permissions ?? [];
  if (have.includes("*")) return true;
  return perm.split("|").some((p) => have.includes(p));
}

export type EnquiryStatus = "new" | "contacted" | "in_progress" | "converted" | "closed";

export type Enquiry = {
  id: number;
  name: string;
  email: string;
  phone: string;
  message: string;
  course: string;
  country: string;
  visaType: string;
  source: "contact" | "visa" | "visa-check" | "popup" | "form";
  status: EnquiryStatus;
  notes: string;
  details: { label: string; value: string }[];
  createdAt: string;
  updatedAt: string;
  formId: number | null;
  formName: string;
  campaign: string;
  utmSource: string;
  utmMedium: string;
  utmCampaign: string;
  referrerHost: string;
  landingPath: string;
  channel: string;
};

/** Where a lead came from, in one short line ("facebook", "google.com", "Direct / not tracked"). */
export const leadSource = (e: Pick<Enquiry, "campaign" | "utmSource" | "referrerHost">) => e.campaign || e.utmSource || e.referrerHost || "";

export type Subscriber = { id: number; email: string; createdAt: string };

export type Paged<T> = { items: T[]; total: number; page: number; pageSize: number };

export type LabelCount = { label: string; count: number };

export type Stats = {
  totalEnquiries: number;
  newEnquiries: number;
  enquiriesLast7Days: number;
  enquiriesPrevious7Days: number;
  totalSubscribers: number;
  daily: { day: string; count: number }[];
  byStatus: LabelCount[];
  bySource: LabelCount[];
  byCountry: LabelCount[];
  byCampaign: LabelCount[];
  byForm: LabelCount[];
};

export const statuses: { value: EnquiryStatus; label: string }[] = [
  { value: "new", label: "New" },
  { value: "contacted", label: "Contacted" },
  { value: "in_progress", label: "In progress" },
  { value: "converted", label: "Converted" },
  { value: "closed", label: "Closed" },
];

export const statusLabel = (s: string) => statuses.find((x) => x.value === s)?.label ?? s;
export const sourceLabel = (s: string) =>
  ({ visa: "Visa enquiry", "visa-check": "Free visa check", popup: "Popup (email + phone)", form: "Lead form", "walk-in": "Walk-in (office)" })[s] ?? "Contact form";
export const sources = [
  { value: "contact", label: "Contact form" },
  { value: "visa", label: "Visa enquiry" },
  { value: "visa-check", label: "Free visa check" },
  { value: "popup", label: "Popup (email + phone)" },
  { value: "form", label: "Lead forms (all)" },
  { value: "walk-in", label: "Walk-in (office)" },
];

export class AdminApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public fields: Record<string, string> = {},
    public data: Record<string, unknown> = {},
  ) {
    super(message);
  }
}

/** Fetch from /api/admin. A 401 sends the browser to the login page. */
export async function adminApi<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api/admin${path}`, {
      method: init.method ?? "GET",
      credentials: "same-origin",
      headers: init.body !== undefined ? { "Content-Type": "application/json" } : undefined,
      body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
      cache: "no-store",
    });
  } catch {
    throw new AdminApiError("Can't reach the server. Check your connection.", 0);
  }
  const data = await res.json().catch(() => ({}));
  if (res.status === 401 && !path.startsWith("/auth/login")) {
    const here = window.location.pathname + window.location.search;
    window.location.assign(`/admin/login?next=${encodeURIComponent(here)}`);
  }
  if (!res.ok) {
    throw new AdminApiError(data.error ?? "Something went wrong.", res.status, data.fields ?? {}, data);
  }
  return data as T;
}

const dateFmt = new Intl.DateTimeFormat("en-GB", {
  timeZone: "Asia/Kathmandu",
  day: "numeric",
  month: "short",
  year: "numeric",
});
const dateTimeFmt = new Intl.DateTimeFormat("en-GB", {
  timeZone: "Asia/Kathmandu",
  day: "numeric",
  month: "short",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});

export const formatDate = (iso: string) => dateFmt.format(new Date(iso));
export const formatDateTime = (iso: string) => dateTimeFmt.format(new Date(iso));
export const formatNumber = (n: number) => n.toLocaleString("en-US");

// ---------- Website content ----------

export type AdminSettings = Settings & { notifications: { enquiryEmails: string } };

export type SettingsResponse = {
  settings: AdminSettings;
  updatedAt: string | null;
  emailConfigured: boolean;
  paymentOptions: string[];
};

export type AdminStudent = {
  id: number;
  name: string;
  country: string;
  quote: string;
  course: string;
  photo: string;
  position: number;
  published: boolean;
};

export type AdminPage = {
  slug: string;
  title: string;
  body: string;
  published: boolean;
  section: "company" | "related";
  updatedAt: string;
};

/** Upload an image; returns its URL (e.g. /api/uploads/abc.jpg). */
export async function adminUpload(file: Blob, filename = "photo.jpg"): Promise<string> {
  const form = new FormData();
  form.append("file", file, filename);
  let res: Response;
  try {
    res = await fetch("/api/admin/uploads", {
      method: "POST",
      credentials: "same-origin",
      headers: { "X-Requested-With": "kansas-admin" },
      body: form,
    });
  } catch {
    throw new AdminApiError("Can't reach the server. Check your connection.", 0);
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new AdminApiError(data.error ?? "Upload failed.", res.status);
  return data.url as string;
}

// ---------- Push notifications ----------

export type PushNotification = {
  id: number;
  title: string;
  body: string;
  link: string;
  sentBy: string;
  status: "sending" | "sent" | "failed";
  recipients: number;
  delivered: number;
  failed: number;
  createdAt: string;
  finishedAt: string | null;
};

export type PushOverview = { configured: boolean; subscribers: number; items: PushNotification[] };

// ---------- Student portal, AI and tools ----------

export type ToolsFigures = import("./content").Tools;
export type AISettings = {
  chatEnabled: boolean;
  chatMaxMessages: number;
  chatDailyPerVisitor: number;
  practiceEnabled: boolean;
  ieltsEnabled: boolean;
  practiceDailyPerStudent: number;
  dailyCallLimit: number;
};
export type AIUsage = { feature: string; calls: number; inputTokens: number; outputTokens: number };
export type AIOverview = { settings: AISettings; configured: boolean; model: string; today: AIUsage[]; last30Days: AIUsage[] };
export type InterviewKindInfo = { key: string; name: string; country: string; about: string; categories: { key: string; label: string }[] };
export type Question = { id: number; kind: string; category: string; question: string; guidance: string; active: boolean; updatedAt: string };
export type StudentAccountRow = {
  id: number;
  email: string;
  name: string;
  picture: string;
  phone: string;
  destination: string;
  studyLevel: string;
  course: string;
  university: string;
  intake: string;
  createdAt: string;
  lastLoginAt: string | null;
  hasGoogle: boolean;
  hasPassword: boolean;
  emailVerified: boolean;
  sessions: number;
  averageScore: number | null;
  lastPractice: string | null;
};
export type ChatSummary = {
  id: string;
  studentName: string;
  studentEmail: string;
  messageCount: number;
  preview: string;
  createdAt: string;
  updatedAt: string;
  messages?: { role: "user" | "assistant"; content: string; createdAt: string }[];
};
export type AdminGuide = {
  slug: string;
  title: string;
  summary: string;
  topic: string;
  body: string;
  sources: string;
  verifiedOn: string | null;
  changeNote: string;
  published: boolean;
  createdAt: string;
  updatedAt: string;
};

// ---------- Blog ----------

export type AdminBlogPost = {
  id: number;
  slug: string;
  title: string;
  summary: string;
  metaDescription: string;
  body: string;
  image: string;
  imageAlt: string;
  tags: string[];
  published: boolean;
  publishedAt: string | null;
  createdAt: string;
  updatedAt: string;
};

/** Shrinks a photo to at most `max` px wide and re-encodes it as JPEG before upload. */
export async function shrinkImage(file: File, max = 1600): Promise<Blob> {
  const bmp = await createImageBitmap(file);
  const scale = Math.min(1, max / bmp.width);
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(bmp.width * scale);
  canvas.height = Math.round(bmp.height * scale);
  const ctx = canvas.getContext("2d")!;
  ctx.fillStyle = "#fff";
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.drawImage(bmp, 0, 0, canvas.width, canvas.height);
  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error("Couldn't read the image."))), "image/jpeg", 0.85));
}

// ---------- Visitor analytics ----------

export type Period = "today" | "week" | "month" | "all";
export const periods: { value: Period; label: string }[] = [
  { value: "today", label: "Today" },
  { value: "week", label: "7 days" },
  { value: "month", label: "30 days" },
  { value: "all", label: "All time" },
];
export type VisitCounts = { visits: number; visitors: number };
export type CountRow = { label: string; visits: number; visitors: number };
export type AnalyticsOverview = {
  overview: { today: VisitCounts; week: VisitCounts; month: VisitCounts; all: VisitCounts; topPage: CountRow; topReferrer: CountRow };
  online: number;
};
export type LocationRow = { country: string; city: string; visitors: number; visits: number; lastVisit: string };
export type MapPoint = LocationRow & { lat: number; lng: number; pages: string[] };
export type Realtime = { online: number; pages: CountRow[]; windowMinutes: number };

const regionNames = typeof Intl !== "undefined" && "DisplayNames" in Intl ? new Intl.DisplayNames(["en"], { type: "region" }) : null;
/** "NP" → "Nepal"; empty for unknown. */
export function countryName(code: string) {
  if (!code) return "";
  if (code === "T1") return "Tor network";
  try {
    return regionNames?.of(code) ?? code;
  } catch {
    return code;
  }
}

/** Map colours: the four main markets get their own hue, everywhere else is neutral grey. */
export const countryColors: { code: string; label: string; color: string }[] = [
  { code: "NP", label: "Nepal", color: "#008a17" },
  { code: "GB", label: "United Kingdom", color: "#257de0" },
  { code: "AU", label: "Australia", color: "#f2a600" },
  { code: "US", label: "United States", color: "#ec4647" },
];
export const otherCountryColor = "#8c8c8c";
export const countryColor = (code: string) => countryColors.find((c) => c.code === code)?.color ?? otherCountryColor;

// ---------- Course finder (UK courses from UCAS data) ----------

export type Course = {
  id: string;
  courseId: string;
  title: string;
  code: string;
  level: string;
  year: number;
  providerId: string;
  provider: string;
  town: string;
  campus: string;
  region: string;
  country: string;
  qualification: string;
  mode: string;
  startMonth: string;
  startYear: number | null;
  duration: string;
  tariffMin: number | null;
  tariffMax: number | null;
  international: boolean;
  subjects: string[];
};

export type CourseDetail = Course & {
  qualificationFull: string;
  entry: { name: string; grades: string; requirements: string }[];
  notAccepted: string[];
  vacancies: string[];
  importedAt: string;
  scholarships: Scholarship[];
};

/** A scholarship from the UCAS scholarship data. */
export type Scholarship = {
  id: string;
  name: string;
  nationalities: string[];
  levels: string[];
  value: string;
  amountMin: number | null;
  amountMax: number | null;
  deadline: string | null;
  places: string;
};

/** "£3,000" rather than UCAS's "£3,000.00". */
export const scholarshipValue = (s: Scholarship) => s.value.replace(/\.00\b/g, "") || "Amount not listed";

export type CourseFacet = { value: string; count: number };
export type CourseFilters = {
  providers: CourseFacet[];
  countries: CourseFacet[];
  modes: CourseFacet[];
  years: CourseFacet[];
  levels: CourseFacet[];
  total: number;
  imported: string | null;
};

export function coursePoints(c: Pick<Course, "tariffMin" | "tariffMax">): string {
  if (c.tariffMin == null) return "Not listed";
  return c.tariffMin === c.tariffMax ? String(c.tariffMin) : `${c.tariffMin}–${c.tariffMax}`;
}

export function courseStart(c: Pick<Course, "startMonth" | "startYear">): string {
  return [c.startMonth, c.startYear].filter(Boolean).join(" ") || "Not listed";
}

/** The course's page on the UCAS website. */
export function ucasCourseUrl(c: Pick<Course, "courseId" | "year">): string {
  return `https://digital.ucas.com/coursedisplay/courses/${encodeURIComponent(c.courseId)}?academicYearId=${c.year}`;
}

// ---------- University requirements for Nepali applicants ----------

export type Foundation = "" | "direct" | "below_min" | "always";

export type UniversityRequirement = {
  providerId: string;
  providerName: string;
  partner: boolean;
  ugMinPercent: number | null;
  ugMinGpa: number | null;
  ugFoundation: Foundation;
  pgMinPercent: number | null;
  pgMinGpa: number | null;
  pgThreeYearOk: boolean | null;
  ieltsUgOverall: number | null;
  ieltsUgMin: number | null;
  ieltsPgOverall: number | null;
  ieltsPgMin: number | null;
  englishWaiver: string;
  otherTests: string;
  feeUgMin: number | null;
  feeUgMax: number | null;
  feePgMin: number | null;
  feePgMax: number | null;
  deposit: number | null;
  scholarships: string;
  intakes: string;
  deadlines: string;
  nepalUrl: string;
  notes: string;
  verifiedOn: string | null;
  updatedBy: string;
  updatedAt: string | null;
};

export type University = {
  id: string;
  name: string;
  town: string;
  courses: number;
  ugCourses: number;
  pgCourses: number;
  website: string;
  ucasCode: string;
  ukprn: string;
  region: string;
  alias: string;
  intlScholarships: number;
  scholarships?: Scholarship[];
  requirement: UniversityRequirement | null;
};

export const foundationLabels: Record<Foundation, string> = {
  "": "Not known",
  direct: "Direct entry only, no foundation route",
  below_min: "Foundation year if below the minimum",
  always: "Foundation year needed for all +2 students",
};

const gbp = (n: number) => `£${n.toLocaleString("en-GB")}`;

export function feeRange(min: number | null, max: number | null): string {
  if (min == null && max == null) return "";
  if (min == null || max == null || min === max) return gbp((min ?? max)!);
  return `${gbp(min)}–${gbp(max)}`;
}

export function ieltsText(overall: number | null, min: number | null): string {
  if (overall == null) return "";
  return min == null ? `${overall.toFixed(1)} overall` : `${overall.toFixed(1)} overall, no band below ${min.toFixed(1)}`;
}

export function academicText(percent: number | null, gpa: number | null): string {
  return [percent != null && `${percent}%`, gpa != null && `GPA ${gpa.toFixed(2)}`].filter(Boolean).join(" or ");
}

/** A student's results, as a counsellor enters them in the course finder. */
export type StudentProfile = {
  plus2Percent: string;
  plus2Gpa: string;
  bachelorPercent: string;
  bachelorGpa: string;
  bachelorYears: "" | "3" | "4";
  ieltsOverall: string;
  ieltsMin: string;
};

export const emptyProfile: StudentProfile = {
  plus2Percent: "",
  plus2Gpa: "",
  bachelorPercent: "",
  bachelorGpa: "",
  bachelorYears: "",
  ieltsOverall: "",
  ieltsMin: "",
};

export const profileIsEmpty = (p: StudentProfile) => Object.values(p).every((v) => v === "");

export type FitStatus = "meets" | "foundation" | "below" | "check";
export type Fit = { status: FitStatus; points: { ok: boolean | null; text: string }[] };

export const fitLabels: Record<FitStatus, string> = {
  meets: "Meets",
  foundation: "Foundation route",
  below: "Below",
  check: "Check",
};

const num = (v: string) => {
  const n = Number(v);
  return v.trim() === "" || !Number.isFinite(n) ? null : n;
};

/**
 * Compares a student with what a university asks of Nepali applicants for
 * one level of study. Only like is compared with like (percent with
 * percent, GPA with GPA); anything missing on either side becomes "check".
 */
export function assessFit(req: UniversityRequirement | null | undefined, level: string, p: StudentProfile): Fit {
  const points: Fit["points"] = [];
  if (!req) return { status: "check", points: [{ ok: null, text: "No requirements saved for this university yet." }] };
  const pg = level === "Postgraduate";
  const [stuPct, stuGpa] = pg ? [num(p.bachelorPercent), num(p.bachelorGpa)] : [num(p.plus2Percent), num(p.plus2Gpa)];
  const [minPct, minGpa] = pg ? [req.pgMinPercent, req.pgMinGpa] : [req.ugMinPercent, req.ugMinGpa];
  const what = pg ? "Bachelor's" : "+2";

  let academic: boolean | null = null;
  if (stuPct != null && minPct != null) {
    academic = stuPct >= minPct;
    points.push({ ok: academic, text: `${what} ${stuPct}% against a minimum of ${minPct}%` });
  } else if (stuGpa != null && minGpa != null) {
    academic = stuGpa >= minGpa;
    points.push({ ok: academic, text: `${what} GPA ${stuGpa.toFixed(2)} against a minimum of ${minGpa.toFixed(2)}` });
  } else if (minPct == null && minGpa == null) {
    points.push({ ok: null, text: `No ${what} minimum saved for this university.` });
  } else {
    points.push({ ok: null, text: `Enter the student's ${what} ${minPct != null ? "percentage" : "GPA"} to compare (minimum ${academicText(minPct, minGpa)}).` });
  }

  let foundation = false;
  if (!pg && req.ugFoundation === "always") {
    foundation = true;
    points.push({ ok: null, text: "This university asks +2 students to take a foundation year first." });
  } else if (!pg && academic === false && req.ugFoundation === "below_min") {
    foundation = true;
    points.push({ ok: null, text: "A foundation year is offered to students below the minimum." });
  }

  if (pg && p.bachelorYears === "3" && req.pgThreeYearOk === false) {
    academic = false;
    points.push({ ok: false, text: "This university doesn't accept a 3-year bachelor's degree." });
  } else if (pg && p.bachelorYears === "3" && req.pgThreeYearOk == null) {
    points.push({ ok: null, text: "Not known whether a 3-year bachelor's is accepted." });
  }

  const [needO, needMin] = pg ? [req.ieltsPgOverall, req.ieltsPgMin] : [req.ieltsUgOverall, req.ieltsUgMin];
  const [hasO, hasMin] = [num(p.ieltsOverall), num(p.ieltsMin)];
  let english: boolean | null = null;
  if (needO == null) {
    points.push({ ok: null, text: "No IELTS score saved for this university." });
  } else if (hasO == null) {
    points.push({ ok: null, text: `IELTS needed: ${ieltsText(needO, needMin)}.${req.englishWaiver ? ` Waiver: ${req.englishWaiver}` : ""}` });
  } else {
    english = hasO >= needO && (needMin == null || hasMin == null || hasMin >= needMin);
    const parts = [`IELTS ${hasO.toFixed(1)}${hasMin != null ? ` (lowest band ${hasMin.toFixed(1)})` : ""} against ${ieltsText(needO, needMin)}`];
    if (needMin != null && hasMin == null) {
      parts.push("enter the lowest band to check it");
      if (english) english = null;
    }
    points.push({ ok: english, text: parts.join("; ") });
  }

  const status: FitStatus =
    academic === false && !foundation
      ? "below"
      : english === false
        ? "below"
        : foundation
          ? "foundation"
          : academic === true && english === true
            ? "meets"
            : "check";
  return { status, points };
}

// ---------- Interested services ----------

export type Service = {
  id: number;
  name: string;
  category: string;
  description: string;
  public: boolean;
  active: boolean;
  sort: number;
  feeNpr: number | null; // Kansas's own price, used to fill quotes
};
export const serviceCategories: Record<string, string> = {
  visa: "Visa",
  admission: "Admission",
  "test-prep": "Test preparation",
  documentation: "Documents",
  other: "Other",
};

export type PersonRef = { enquiryId: number; name: string; phone: string; email: string };
export type InterestStatus = "interested" | "discussed" | "quoted" | "converted" | "on_hold" | "dropped";
export type Interest = {
  id: number;
  enquiryId: number | null;
  serviceId: number;
  serviceName: string;
  country: string;
  studyLevel: string;
  course: string;
  university: string;
  intake: string | null; // YYYY-MM
  budgetNpr: number | null;
  priority: "low" | "normal" | "high";
  status: InterestStatus;
  dropReason: string;
  ownerId: number | null;
  ownerName: string;
  nextFollowUp: string | null; // YYYY-MM-DD
  notes: string;
  autoCreated: boolean;
  applicationId: number | null;
  createdAt: string;
  updatedAt: string;
  person?: PersonRef;
};
export const interestStatuses: { value: InterestStatus; label: string }[] = [
  { value: "interested", label: "Interested" },
  { value: "discussed", label: "Discussed" },
  { value: "quoted", label: "Quoted" },
  { value: "on_hold", label: "On hold" },
  { value: "converted", label: "Converted" },
  { value: "dropped", label: "Dropped" },
];
export const interestStatusLabel = (s: string) => interestStatuses.find((x) => x.value === s)?.label ?? s;
export const priorities = [
  { value: "high", label: "High" },
  { value: "normal", label: "Normal" },
  { value: "low", label: "Low" },
] as const;
export const studyLevels = ["Foundation / pathway", "Diploma", "Bachelor's", "Master's", "PhD"];
export const interestCountries = ["United Kingdom", "USA", "Australia", "Canada", "India", "New Zealand", "Japan", "Korea", "Europe"];

export type ApplicationStage =
  | "documents"
  | "applied"
  | "offer"
  | "deposit"
  | "cas_coe"
  | "visa_lodged"
  | "visa_granted"
  | "ready_to_fly"
  | "departed"
  | "visa_refused"
  | "enrolled"
  | "withdrawn";
export const applicationStages: { value: ApplicationStage; label: string; done?: boolean }[] = [
  { value: "documents", label: "Documents" },
  { value: "applied", label: "Applied" },
  { value: "offer", label: "Offer" },
  { value: "deposit", label: "Deposit paid" },
  { value: "cas_coe", label: "CAS / CoE" },
  { value: "visa_lodged", label: "Visa lodged" },
  { value: "visa_granted", label: "Visa granted", done: true },
  { value: "ready_to_fly", label: "Ready to fly", done: true },
  { value: "departed", label: "Departed", done: true },
  { value: "enrolled", label: "Enrolled", done: true },
  { value: "visa_refused", label: "Visa refused", done: true },
  { value: "withdrawn", label: "Withdrawn", done: true },
];
export const stageLabel = (s: string) => applicationStages.find((x) => x.value === s)?.label ?? s;
export type Application = {
  id: number;
  interestId: number | null;
  enquiryId: number | null;
  serviceId: number;
  serviceName: string;
  country: string;
  university: string;
  course: string;
  intake: string | null;
  stage: ApplicationStage;
  ownerId: number | null;
  ownerName: string;
  notes: string;
  createdAt: string;
  updatedAt: string;
  person?: PersonRef;
};
export type HistoryEvent = { at: string; by: string; field: string; old: string; new: string };
export type Owner = { id: number; name: string; role: string };
export type InterestStats = {
  byIntake: LabelCount[];
  byCountry: LabelCount[];
  byStatus: LabelCount[];
  dropReasons: LabelCount[];
  byService: { service: string; total: number; converted: number; dropped: number }[];
  byStage: LabelCount[];
  drafts: number;
  dueToday: number;
  overdue: number;
  myDueToday: number;
  myOverdue: number;
  openInterests: number;
};

const monthFmt = new Intl.DateTimeFormat("en-GB", { month: "short", year: "numeric", timeZone: "UTC" });
/** "2027-02" → "Feb 2027". */
export const formatMonth = (ym: string | null | undefined) => (ym ? monthFmt.format(new Date(`${ym}-01T00:00:00Z`)) : "");
const dayFmt = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" });
/** "2027-01-05" → "5 Jan 2027". */
export const formatDay = (d: string | null | undefined) => (d ? dayFmt.format(new Date(`${d}T00:00:00Z`)) : "");
/** Today in Nepal, as YYYY-MM-DD. */
export const todayNepal = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
/** NPR in lakh, e.g. 2500000 → "NPR 25 lakh". */
export const formatBudget = (n: number | null) =>
  n == null ? "" : n >= 100000 ? `NPR ${(n / 100000).toLocaleString("en-US", { maximumFractionDigits: 1 })} lakh` : `NPR ${n.toLocaleString("en-US")}`;
/** The facts of an interest in one line: service · country · level · course · intake. */
export const interestLine = (i: Pick<Interest, "serviceName" | "country" | "studyLevel" | "course" | "intake">) =>
  [i.serviceName, i.country, i.studyLevel, i.course, i.intake && `${formatMonth(i.intake)} intake`].filter(Boolean).join(" · ");

// ---------- Quotations ----------

export type QuoteItemKind = "kansas" | "third_party" | "discount";
export type QuoteItem = {
  kind: QuoteItemKind;
  label: string;
  paidTo: string;
  note: string;
  currency: string;
  amount: number | null;
  optional: boolean;
  serviceId: number | null;
};
export type QuoteStatus = "draft" | "sent" | "viewed" | "accepted" | "declined" | "expired" | "superseded" | "revoked";
export type Quotation = {
  id: number;
  interestId: number | null;
  enquiryId: number | null;
  templateId: number | null;
  title: string;
  university: string;
  intake: string | null;
  intro: string;
  terms: string;
  status: QuoteStatus;
  token: string;
  revision: number;
  revisionOf: number | null;
  validUntil: string | null;
  rates: Record<string, number> | null;
  ratesOn: string | null;
  totalNpr: number | null;
  optionalNpr: number | null;
  sentAt: string | null;
  firstViewedAt: string | null;
  viewCount: number;
  respondedAt: string | null;
  response: "" | "accepted" | "declined" | "question";
  responseNote: string;
  replyHandled: boolean;
  createdByName: string;
  sentByName: string;
  createdAt: string;
  updatedAt: string;
  serviceName: string;
  country: string;
  budgetNpr: number | null;
  ownerName: string;
  items: QuoteItem[];
  person?: PersonRef;
};
export type QuoteTemplate = {
  id: number;
  name: string;
  serviceId: number | null;
  serviceName: string;
  country: string;
  studyLevel: string;
  intro: string;
  terms: string;
  items: (QuoteItem & { serviceName?: string })[];
  active: boolean;
  sort: number;
  usedBy: number;
};
export type ExchangeRate = { currency: string; nprPerUnit: number | null; updatedAt: string; updatedByName: string };
export type QuoteStats = {
  replies: number;
  myReplies: number;
  sent30: number;
  accepted30: number;
  expiring: number;
  drafts: number;
  averageNpr: number;
  overBudget: number;
  sentWithBudget: number;
  byService: { service: string; sent: number; accepted: number; average: number }[];
};
export const quoteStatusLabels: Record<QuoteStatus, string> = {
  draft: "Draft",
  sent: "Sent, not opened",
  viewed: "Opened",
  accepted: "Accepted",
  declined: "Declined",
  expired: "Expired",
  superseded: "Replaced",
  revoked: "Withdrawn",
};
export const quoteKindLabels: Record<QuoteItemKind, string> = {
  kansas: "Kansas fees",
  third_party: "Paid to others (estimates)",
  discount: "Discount",
};
/** Currencies a quote line can be in; NPR first. */
export const quoteCurrencies = (rates: ExchangeRate[]) => ["NPR", ...rates.map((r) => r.currency)];
/** Adds up a draft in NPR the same way the server does (rounded to 100). */
export function quoteTotals(items: QuoteItem[], rates: Record<string, number>) {
  let total = 0;
  let optional = 0;
  const missing = new Set<string>();
  let blank = 0;
  for (const it of items) {
    if (it.amount == null) {
      blank++;
      continue;
    }
    const rate = it.currency === "NPR" ? 1 : rates[it.currency];
    if (!rate) {
      missing.add(it.currency);
      continue;
    }
    const v = it.amount * rate;
    if (it.kind === "discount") total -= v;
    else if (it.optional) optional += v;
    else total += v;
  }
  const round = (v: number) => Math.round(v / 100) * 100;
  return { total: Math.max(round(total), 0), optional: round(optional), missing: [...missing], blank };
}
/** NPR in full or in lakh: 2850000 → "NPR 28.5 lakh". */
export const formatNpr = (n: number | null | undefined) => (n == null ? "" : formatBudget(n));
export const quoteLink = (token: string) => (typeof window === "undefined" ? "" : `${window.location.origin}/q/${token}`);

// ---------- Pre-departure ----------

export type DepartureSection = "documents" | "travel" | "money" | "health" | "packing" | "arrival";
export type Departure = {
  id: number;
  applicationId: number;
  country: string;
  city: string;
  flightDate: string | null;
  flightDetails: string;
  arrivalDate: string | null;
  accommodation: string;
  airportPickup: string;
  enrolmentDate: string | null;
  emergencyContact: string;
  briefingId: number | null;
  briefingTitle: string;
  briefingAt: string | null;
  briefingPlace: string;
  briefingAttended: boolean;
  ownerId: number | null;
  ownerName: string;
  notes: string;
  createdAt: string;
  updatedAt: string;
  stage: ApplicationStage;
  serviceName: string;
  university: string;
  course: string;
  intake: string | null;
  enquiryId: number | null;
  requiredTotal: number;
  requiredDone: number;
  nextTask: string;
  nextDue: string | null;
  overdue: number;
  person?: PersonRef;
};
export type DepartureTask = {
  id: number;
  key: string;
  country: string;
  section: DepartureSection;
  label: string;
  help: string;
  dueDays: number | null;
  required: boolean;
  active: boolean;
  sort: number;
};
export type TaskState = DepartureTask & { dueDate: string | null; done: boolean; doneAt: string | null; doneBy: string };
export type GuideSectionKey = "weather" | "transport" | "emergency" | "healthcare" | "work" | "money_sim";
export type GuideSection = {
  country: string;
  section: GuideSectionKey;
  body: string;
  sources: string;
  checkedOn: string | null;
  updatedByName: string;
  updatedAt: string | null;
};
export type Briefing = { id: number; title: string; startsAt: string; place: string; notes: string; invited: number; attended: number; createdAt: string };
export const readiness = (d: { requiredTotal: number; requiredDone: number }) =>
  d.requiredTotal ? Math.round((d.requiredDone * 100) / d.requiredTotal) : 0;

// ---------- Application documents ----------

export type DocStatus = "missing" | "uploaded" | "approved" | "rejected" | "not_needed";
export const docStatusLabels: Record<DocStatus, string> = {
  missing: "Missing",
  uploaded: "To review",
  approved: "Approved",
  rejected: "New copy asked",
  not_needed: "Not needed",
};
export type DocumentType = { id: number; key: string; name: string; help: string; maxFiles: number; active: boolean; sort: number };
export type DocChecklistItem = { typeId: number; typeName: string; stage: string; required: boolean; note: string; sort: number };
export type DocChecklist = {
  id: number;
  country: string;
  serviceId: number | null;
  serviceName: string;
  name: string;
  sourceUrl: string;
  checkedOn: string | null;
  active: boolean;
  updatedAt: string;
  items: DocChecklistItem[];
};
export type PersonDocument = { id: number; typeId: number; typeName: string; fileName: string; contentType: string; sizeBytes: number; uploadedBy: string; createdAt: string };
export type AppDocument = {
  typeId: number;
  key: string;
  name: string;
  help: string;
  maxFiles: number;
  stage: string;
  required: boolean;
  note: string;
  status: DocStatus;
  reason: string;
  reviewedBy: string;
  reviewedAt: string | null;
  files: PersonDocument[];
};
export type AppDocuments = { checklistId: number | null; checklistName: string; sourceUrl: string; items: AppDocument[] };
export type DocCount = { required: number; done: number; toReview: number };
export const formatBytes = (n: number) => (n < 1024 * 1024 ? `${Math.max(1, Math.round(n / 1024))} KB` : `${(n / 1024 / 1024).toFixed(1)} MB`);

/** Upload a file as multipart to /api/admin (the custom header passes the CSRF check). */
export async function adminUploadDocument<T>(path: string, fields: Record<string, string>, file: File): Promise<T> {
  const fd = new FormData();
  for (const [k, v] of Object.entries(fields)) fd.append(k, v);
  fd.append("file", file);
  let res: Response;
  try {
    res = await fetch(`/api/admin${path}`, { method: "POST", credentials: "same-origin", headers: { "X-Requested-With": "kansas-admin" }, body: fd });
  } catch {
    throw new AdminApiError("Can't reach the server. Check your connection.", 0);
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new AdminApiError(data.fields?.file ?? data.fields?.typeId ?? data.error ?? "Upload failed.", res.status, data.fields ?? {}, data);
  return data as T;
}

// ---------- Visa stage ----------

export type VisaAppointment = {
  id: number;
  visaId: number;
  kind: "biometrics" | "medical" | "submission" | "interview" | "other";
  startsAt: string;
  place: string;
  bring: string;
  studentNote: string;
  status: "booked" | "attended" | "missed" | "rescheduled" | "cancelled";
};
export type VisaRequest = {
  id: number;
  visaId: number;
  receivedOn: string;
  dueOn: string;
  summary: string;
  studentText: string;
  status: "open" | "answered" | "closed";
  answeredOn: string | null;
  typeIds: number[];
  typeNames: string[];
};
export type Visa = {
  id: number;
  applicationId: number;
  lodgedOn: string | null;
  reference: string;
  plannedLodgeOn: string | null;
  funds: import("@/lib/funding").FundsInput;
  fundsNote: string;
  fundsCheckedBy: string;
  fundsCheckedAt: string | null;
  decision: "" | "granted" | "refused" | "withdrawn";
  decidedOn: string | null;
  validFrom: string | null;
  validTo: string | null;
  enterBy: string | null;
  conditions: string;
  refusalReason: string;
  reviewPossible: boolean;
  reviewDeadline: string | null;
  notes: string;
  stage: string;
  country: string;
  usualDays: number | null;
  appointments: VisaAppointment[];
  requests: VisaRequest[];
};
export type NextStep = { kind: string; text: string; href: string; due?: string; late?: boolean };
export type VisaFlag = { nextAppointment: string | null; nextKind: string; requestDue: string | null; waitingDays: number | null; delayed: boolean };
export const appointmentKinds: { value: VisaAppointment["kind"]; label: string }[] = [
  { value: "biometrics", label: "Biometrics" },
  { value: "medical", label: "Medical / TB test" },
  { value: "submission", label: "Document submission" },
  { value: "interview", label: "Visa interview" },
  { value: "other", label: "Other" },
];
export const appointmentKindLabel = (k: string) => appointmentKinds.find((x) => x.value === k)?.label ?? k;
export const appointmentStatuses: VisaAppointment["status"][] = ["booked", "attended", "missed", "rescheduled", "cancelled"];

// ---------- Partners and invoicing ----------

export type CurrencyAmount = { currency: string; amount: number };
export type PartnerContact = { id?: number; name: string; role: string; email: string; phone: string; isBilling: boolean };
export type PartnerCommission = {
  id: number;
  partnerId: number;
  serviceId: number | null;
  serviceName: string;
  label: string;
  basis: "gross" | "net";
  kind: "percent" | "fixed";
  rate: number;
  currency: string;
  triggerStage: string;
  notes: string;
  active: boolean;
};
export type Partner = {
  id: number;
  name: string;
  kind: string;
  country: string;
  city: string;
  website: string;
  agreementStart: string | null;
  agreementEnd: string | null;
  billingAddress: string;
  notes: string;
  active: boolean;
  applications: number;
  outstanding: CurrencyAmount[] | null;
  contacts?: PartnerContact[];
  commissions?: PartnerCommission[] | null;
};
export type InvoiceItem = { description: string; quantity: number; unitAmount: number; amount?: number };
export type InvoicePayment = { id: number; amount: number; paidOn: string; method: string; reference: string; by: string; createdAt: string };
export type Invoice = {
  id: number;
  number: string | null;
  kind: "commission" | "client";
  partnerId: number | null;
  partnerName: string;
  personName: string;
  enquiryId: number | null;
  applicationId: number | null;
  commissionId: number | null;
  billTo: string;
  status: "draft" | "issued" | "part_paid" | "paid" | "void";
  currency: string;
  issueDate: string | null;
  dueDate: string | null;
  taxLabel: string;
  taxPercent: number;
  subtotal: number;
  discount: number;
  tax: number;
  total: number;
  paid: number;
  notes: string;
  internalNote: string;
  voidReason: string;
  emailedAt: string | null;
  createdBy: string;
  createdAt: string;
  overdue: boolean;
  items?: InvoiceItem[];
  payments?: InvoicePayment[];
  scheduleIds?: number[];
};
export type InvoiceSchedule = {
  id: number;
  applicationId: number;
  description: string;
  amount: number;
  currency: string;
  dueStage: string;
  dueOn: string | null;
  invoiceId: number | null;
  invoiceNumber: string;
};
export type DueItem = {
  kind: "commission" | "schedule";
  applicationId: number;
  personName: string;
  partnerId: number | null;
  partnerName: string;
  commissionId: number | null;
  scheduleId: number | null;
  description: string;
  amount: number | null;
  currency: string;
  stage: string;
  since: string;
};
export type InvoicingSettings = { prefix: string; taxNumber: string; bankDetails: string; footer: string; dueDays: number };
export const invoiceStatusLabels: Record<Invoice["status"], string> = { draft: "Draft", issued: "Issued", part_paid: "Part paid", paid: "Paid", void: "Void" };
export const partnerKindLabels: Record<string, string> = { university: "University", college: "College", school: "School", aggregator: "Aggregator", other: "Other" };
export function formatMoney(currency: string, n: number) {
  try {
    return new Intl.NumberFormat("en-GB", { style: "currency", currency, currencyDisplay: "code", minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(n);
  } catch {
    return `${currency} ${n.toFixed(2)}`;
  }
}
export const amounts = (list: CurrencyAmount[] | null | undefined) => (list?.length ? list.map((x) => formatMoney(x.currency, x.amount)).join(" · ") : "—");

// ---------- Tasks ----------

export type TaskComment = { id: number; body: string; author: string; authorId: number | null; createdAt: string };
export type Task = {
  id: number;
  title: string;
  details: string;
  kind: "todo" | "call" | "email" | "meeting" | "document" | "payment";
  priority: "low" | "normal" | "high";
  status: "open" | "done" | "cancelled";
  personName: string;
  enquiryId: number | null;
  applicationId: number | null;
  application: string;
  assigneeId: number | null;
  assigneeName: string;
  dueOn: string | null;
  dueTime: string | null;
  repeat: "" | "daily" | "weekly" | "monthly";
  doneAt: string | null;
  doneBy: string;
  nextTaskId: number | null;
  createdById: number | null;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  overdue: boolean;
  commentCount: number;
  comments?: TaskComment[];
};
export type TaskStaff = { id: number; name: string; role: string };
export type TaskCounts = { overdue: number; today: number; week: number; noDate: number };
export type TeamLoad = { userId: number | null; name: string; open: number; overdue: number; today: number; done7: number };
export type FollowUp = { interestId: number; enquiryId: number | null; personName: string; service: string; country: string; status: string; nextFollowUp: string; overdue: boolean };
export type TaskSummary = { counts: TaskCounts; staff: TaskStaff[]; kinds: string[]; me: number; all: boolean; followUps?: FollowUp[]; team?: TeamLoad[] };
export const taskKindLabels: Record<Task["kind"], string> = { todo: "To-do", call: "Call", email: "Email", meeting: "Meeting", document: "Document", payment: "Payment" };
export const taskRepeatLabels: Record<Task["repeat"], string> = { "": "Doesn't repeat", daily: "Every day", weekly: "Every week", monthly: "Every month" };

// ---------- Office check-in ----------

export type OfficeVisit = {
  id: number;
  day: string;
  number: number;
  name: string;
  phone: string;
  email: string;
  enquiryId: number | null;
  returning: boolean;
  reason: string;
  note: string;
  via: "qr" | "desk";
  status: "waiting" | "with_staff" | "done" | "left";
  assignedTo: number | null;
  assignedName: string;
  outcome: string;
  createdAt: string;
  calledAt: string | null;
  finishedAt: string | null;
  applications: number;
  owner: string;
  ownerId: number | null;
  previousVisit: string | null;
};
export type VisitStats = {
  visits: number;
  new: number;
  waiting: number;
  withStaff: number;
  done: number;
  left: number;
  avgWaitMin: number | null;
  avgVisitMin: number | null;
  byReason: { label: string; count: number }[];
  byDay: { label: string; count: number }[];
};
export const visitReasonLabels: Record<string, string> = {
  counselling: "Advice",
  documents: "Documents",
  application: "Application update",
  visa: "Visa",
  classes: "Classes",
  payment: "Payment",
  other: "Other",
};

// ---------- Email and SMS ----------

export type Channel = "email" | "sms";
export type MessageTemplate = { id: number; name: string; channel: Channel; subject: string; body: string; archived: boolean; updatedAt: string };
export type Placeholder = { Key: string; Label: string };
export type MessageStatus = "queued" | "sending" | "sent" | "failed" | "cancelled" | "expired";
export type SentMessage = {
  id: number;
  enquiryId: number | null;
  enquiryName: string;
  channel: Channel;
  to: string;
  subject: string;
  body: string;
  templateId: number | null;
  templateName: string;
  status: MessageStatus;
  error: string;
  segments: number;
  sentBy: number | null;
  sentByName: string;
  createdAt: string;
  sentAt: string | null;
};
export const messageStatusLabels: Record<MessageStatus, string> = {
  queued: "Waiting for set-up",
  sending: "Sending",
  sent: "Sent",
  failed: "Failed",
  cancelled: "Cancelled",
  expired: "Not sent (expired)",
};

// ---------- Campaigns ----------

export type CampaignAudience = { kind: "enquiries" | "subscribers"; statuses: string[]; sources: string[]; country: string; serviceId: number; from: string; to: string };
export type CampaignStatus = "draft" | "sending" | "paused" | "done" | "cancelled";
export type CampaignCounts = { total: number; queued: number; sent: number; failed: number; skipped: number; cancelled: number; unsubscribed: number };
export type Campaign = {
  id: number;
  name: string;
  channel: Channel;
  audience: CampaignAudience;
  subject: string;
  body: string;
  status: CampaignStatus;
  createdByName: string;
  sentByName: string;
  createdAt: string;
  updatedAt: string;
  startedAt: string | null;
  finishedAt: string | null;
  counts: CampaignCounts;
};
export type CampaignRecipient = { id: number; enquiryId: number | null; name: string; address: string; status: string; error: string; sentAt: string | null; unsubscribedAt: string | null };
export type OptOut = { id: number; address: string; channel: Channel; via: "link" | "staff"; note: string; byName: string; createdAt: string };
export const campaignStatusLabels: Record<CampaignStatus, string> = { draft: "Draft", sending: "Sending", paused: "Paused", done: "Sent", cancelled: "Cancelled" };

// ---------- Business reports ----------

export type ReportRange = { from: string; to: string };
export type ReportHeadline = {
  leads: number;
  enquiries: number;
  applications: number;
  visasGranted: number;
  visasRefused: number;
  departed: number;
  received?: CurrencyAmount[];
};
export type ReportSourceRow = { source: string; leads: number; applied: number; granted: number };
export type ReportFunnel = { leads: number; interest: number; applied: number; offer: number; lodged: number; granted: number; departed: number };
export type VisaDecisionRow = { country: string; granted: number; refused: number };
export type TeamRow = {
  userId: number;
  name: string;
  interests: number;
  applications: number;
  stageMoves: number;
  visasGranted: number;
  tasksDone: number;
  tasksOverdue: number;
  visitorsSeen: number;
  messagesSent: number;
};
export type ReportMoney = { invoiced: CurrencyAmount[]; received: CurrencyAmount[]; outstanding: CurrencyAmount[]; overdue: CurrencyAmount[]; overdueCount: number };
export type BusinessReport = {
  headline: ReportHeadline;
  series: { day: string; count: number }[];
  bySource: LabelCount[];
  byCountry: LabelCount[];
  sources: ReportSourceRow[];
  funnel: ReportFunnel;
  stagesReached: LabelCount[];
  pipeline: LabelCount[];
  visaDecisions: VisaDecisionRow[];
  team: TeamRow[];
  money?: ReportMoney;
};
export type ReportResponse = {
  range: ReportRange;
  previous: ReportRange;
  report: BusinessReport;
  previousHeadline: ReportHeadline;
  weekly: boolean;
  money: boolean;
};
export type WeeklyPreview = { subject: string; body: string; range: ReportRange; emailReady: boolean; on: boolean };

/** A CSV file from rows of cells; quotes every cell so commas and quotes are safe. */
export function downloadCSV(filename: string, rows: (string | number)[][]) {
  const text = rows
    .map((r) =>
      r
        .map((c) => {
          let v = String(c);
          if (typeof c === "string" && /^[=+\-@\t\r]/.test(v)) v = "'" + v; // never let a spreadsheet run it as a formula
          return `"${v.replace(/"/g, '""')}"`;
        })
        .join(","),
    )
    .join("\r\n");
  const url = URL.createObjectURL(new Blob(["\ufeff" + text], { type: "text/csv;charset=utf-8" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

// ---------- Automations ----------

export type AutomationTrigger = "new_enquiry" | "stage";
export type AutomationStepType = "assign" | "task" | "message";
export type AutomationStep = {
  type: AutomationStepType;
  staffIds?: number[];
  title?: string;
  kind?: Task["kind"];
  priority?: "low" | "normal" | "high";
  dueDays?: number;
  assigneeId?: number;
  templateId?: number;
};
export type AutomationConditions = { sources: string[] | null; formId: number; countries: string[] | null; stages: string[] | null };
export type Automation = {
  id: number;
  name: string;
  trigger: AutomationTrigger;
  conditions: AutomationConditions;
  steps: AutomationStep[];
  enabled: boolean;
  activeSince: string | null;
  updatedBy: string;
  updatedAt: string;
  runs30: number;
  problems30: number;
  lastRun: string | null;
};
export type AutomationRunStep = { type: string; outcome: "done" | "skipped" | "failed"; note: string };
export type AutomationRun = {
  id: number;
  enquiryId: number | null;
  applicationId: number | null;
  personName: string;
  status: "running" | "done" | "partly" | "failed";
  steps: AutomationRunStep[];
  createdAt: string;
};
export type AutomationOption = { id: number; name: string; note?: string };
export type AutomationOptions = {
  staff: AutomationOption[];
  forms: AutomationOption[];
  templates: AutomationOption[]; // note = "email" | "sms"
  sources: string[];
  stages: string[];
  taskKinds: Task["kind"][];
  email: boolean;
  sms: boolean;
};
export const automationRunLabels: Record<AutomationRun["status"], string> = { running: "Running", done: "Done", partly: "Partly done", failed: "Failed" };

const orList = (items: string[]) => (items.length <= 1 ? items.join("") : `${items.slice(0, -1).join(", ")} or ${items[items.length - 1]}`);

/** automationWhen describes the trigger in plain words. */
export function automationWhen(trigger: AutomationTrigger, c: AutomationConditions, o: AutomationOptions | null): string {
  const countries = c.countries ?? [];
  if (trigger === "stage") {
    const stages = (c.stages ?? []).map((s) => stageLabel(s));
    let s = `When an application reaches ${stages.length ? orList(stages.map((x) => `“${x}”`)) : "a stage (choose one)"}`;
    if (countries.length) s += ` for ${orList(countries)}`;
    return s;
  }
  let s = "When a new enquiry comes in";
  const srcs = c.sources ?? [];
  if (srcs.length) s += ` from the ${orList(srcs.map((x) => sourceLabel(x).replace(" (all)", "")))}`;
  if (c.formId) s += ` through “${o?.forms.find((f) => f.id === c.formId)?.name ?? "a lead form"}”`;
  if (countries.length) s += ` about ${orList(countries)}`;
  return s;
}

/** automationStepText describes one step in plain words. */
export function automationStepText(st: AutomationStep, o: AutomationOptions | null): string {
  const staff = (id: number) => o?.staff.find((x) => x.id === id)?.name ?? "someone";
  if (st.type === "assign") {
    const ids = st.staffIds ?? [];
    if (!ids.length) return "give it to staff (choose who)";
    return `give it to ${orList(ids.map(staff))}${ids.length > 1 ? " in turn" : ""}, if nobody looks after it yet`;
  }
  if (st.type === "task") {
    const d = st.dueDays ?? 0;
    const due = d === 0 ? "due the same day" : d === 1 ? "due the next day" : `due in ${d} days`;
    const kind = taskKindLabels[st.kind ?? "todo"].toLowerCase();
    return `add a ${kind} task “${st.title || "…"}” for ${st.assigneeId ? staff(st.assigneeId) : "whoever looks after it"}, ${due}`;
  }
  const t = o?.templates.find((x) => x.id === st.templateId);
  return t ? `send the ${t.note === "sms" ? "SMS" : "email"} “${t.name}” to the student` : "send a template (choose one)";
}
