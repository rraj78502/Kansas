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
  source: "contact" | "visa";
  status: EnquiryStatus;
  notes: string;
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
export const sourceLabel = (s: string) => (s === "visa" ? "Visa enquiry" : "Contact form");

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
