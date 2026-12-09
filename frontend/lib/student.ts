// Client for the student portal API (/api/student/*).

export class StudentApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public fields: Record<string, string> = {},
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
export async function studentApi<T>(path: string, init: { method?: string; body?: unknown; quiet?: boolean } = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api/student${path}`, {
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
  if (!res.ok) throw new StudentApiError(data.error ?? "Something went wrong.", res.status, data.fields ?? {});
  return data as T;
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
