import type { Settings } from "./content";

// Client for the Go admin API. All requests are same-origin; the session lives
// in an HttpOnly cookie scoped to /api/admin.

export type AdminUser = {
  id: number;
  email: string;
  name: string;
  createdAt: string;
  lastLoginAt: string | null;
};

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
  source: "contact" | "visa" | "visa-check" | "popup";
  status: EnquiryStatus;
  notes: string;
  details: { label: string; value: string }[];
  createdAt: string;
  updatedAt: string;
};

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
  ({ visa: "Visa enquiry", "visa-check": "Free visa check", popup: "Popup (email + phone)" })[s] ?? "Contact form";
export const sources = [
  { value: "contact", label: "Contact form" },
  { value: "visa", label: "Visa enquiry" },
  { value: "visa-check", label: "Free visa check" },
  { value: "popup", label: "Popup (email + phone)" },
];

export class AdminApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public fields: Record<string, string> = {},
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
    throw new AdminApiError(data.error ?? "Something went wrong.", res.status, data.fields ?? {});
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
};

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
