// Client for the student portal API (/api/student/*).

export class StudentApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public fields: Record<string, string> = {},
    public data: Record<string, unknown> = {},
  ) {
    super(message);
  }
}

export type StudentAccount = {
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
  hasGoogle: boolean;
  hasPassword: boolean;
  emailVerified: boolean;
  /** Set when an admin is signed in as this student. */
  impersonatedBy?: string;
};

export type PracticeQuestion = { id: number; category: string; question: string };
export type PracticeAnswer = { questionId: number; answer: string; seconds: number };
export type AnswerScore = {
  questionId: number;
  content: number;
  communication: number;
  language: number;
  feedback: string;
  tip: string;
  redFlags: string[];
};
export type PracticeResult = {
  overall: number;
  summary: string;
  fixFirst: string;
  strengths: string[];
  improvements: string[];
  answers: AnswerScore[];
  categories: Record<string, number>;
};
export type PracticeSession = {
  id: number;
  kind: string;
  category: string;
  status: "in_progress" | "scoring" | "scored" | "failed";
  questions: PracticeQuestion[];
  answers: PracticeAnswer[];
  result: PracticeResult | null;
  overall: number | null;
  error?: string;
  createdAt: string;
  finishedAt: string | null;
};
export type InterviewKind = {
  key: string;
  name: string;
  country: string;
  about: string;
  categories: { key: string; label: string; count: number }[];
};

/** Fetch from /api/student. Sends people to the login page when signed out (unless quiet). */
export async function studentApi<T>(path: string, init: { method?: string; body?: unknown; quiet?: boolean; base?: string } = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${init.base ?? "/api/student"}${path}`, {
      method: init.method ?? "GET",
      credentials: "same-origin",
      headers: init.body !== undefined ? { "Content-Type": "application/json" } : undefined,
      body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
      cache: "no-store",
    });
  } catch {
    throw new StudentApiError("Can't reach the server. Check your connection.", 0);
  }
  const data = await res.json().catch(() => ({}));
  if (res.status === 401 && !init.quiet) {
    const here = window.location.pathname + window.location.search;
    window.location.assign(`/account/login?next=${encodeURIComponent(here)}`);
  }
  if (res.status === 403 && data.needsPhone && !init.quiet) {
    const here = window.location.pathname + window.location.search;
    window.location.assign(`/account/complete?next=${encodeURIComponent(here)}`);
  }
  if (!res.ok) throw new StudentApiError(data.error ?? "Something went wrong.", res.status, data.fields ?? {}, data);
  return data as T;
}

/** Same rules as the API: a Nepali mobile (98/97/96 + 8 digits, optional +977)
 *  or an international number with its country code. Returns +<country><number>. */
export function normalizePhone(input: string): string | null {
  let p = input.trim().replace(/[\s\-().]/g, "");
  const np = p.match(/^(?:\+?977|00977)?(9[678]\d{8})$/);
  if (np) return "+977" + np[1];
  if (p.startsWith("00")) p = "+" + p.slice(2);
  return /^\+[1-9]\d{7,14}$/.test(p) && !p.startsWith("+977") ? p : null;
}
export const phoneHint = "Nepal: 98XXXXXXXX. Other countries: start with + and the country code.";
export const phoneError = "Enter a valid mobile number, e.g. 98XXXXXXXX, or start with + and the country code.";

/** Only our own pages, for ?next= after signing in. */
export function safeNextPath(next: string | null | undefined, fallback = "/account") {
  return next && /^\/(account|tools|counsellor|guides|ielts)(\/|$|\?)/.test(next) && !next.startsWith("//") ? next : fallback;
}

export const destinations: { code: string; name: string }[] = [
  { code: "gb", name: "United Kingdom" },
  { code: "us", name: "USA" },
  { code: "au", name: "Australia" },
  { code: "ca", name: "Canada" },
  { code: "in", name: "India" },
];
export const studyLevels = [
  { key: "foundation", label: "Foundation" },
  { key: "diploma", label: "Diploma" },
  { key: "bachelor", label: "Bachelor's" },
  { key: "master", label: "Master's" },
  { key: "phd", label: "PhD" },
];

const dateFmt = new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Kathmandu", day: "numeric", month: "short", year: "numeric" });
export const formatDay = (iso: string) => dateFmt.format(new Date(iso));

/** Label for a 0–10 score. */
export function scoreBand(score: number): { label: string; tone: "good" | "ok" | "weak" } {
  if (score >= 8) return { label: "Ready", tone: "good" };
  if (score >= 6) return { label: "Nearly there", tone: "ok" };
  return { label: "Needs work", tone: "weak" };
}
