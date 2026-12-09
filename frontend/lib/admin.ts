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
