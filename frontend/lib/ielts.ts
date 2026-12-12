// IELTS practice: types matching the Go API (internal/ielts and api/ielts*.go),
// URL helpers, and the gap-fill template parser.

import { studentApi } from "./student";

export type Skill = "listening" | "reading" | "writing" | "speaking";
export const skills: Skill[] = ["listening", "reading", "writing", "speaking"];
export const partCount: Record<Skill, number> = { listening: 4, reading: 3, writing: 2, speaking: 3 };
export const skillLabel: Record<Skill, string> = { listening: "Listening", reading: "Reading", writing: "Writing", speaking: "Speaking" };
export const partWord: Record<Skill, string> = { listening: "Part", reading: "Passage", writing: "Task", speaking: "Part" };

export type BookKind = "academic" | "general";
export type UrlKind = "academic" | "general-training";
export const urlKind = (k: BookKind): UrlKind => (k === "general" ? "general-training" : "academic");
export const bookKind = (u: string): BookKind | null => (u === "academic" ? "academic" : u === "general-training" ? "general" : null);
export const kindLabel = (k: BookKind) => (k === "general" ? "General Training" : "Academic");

export const sectionPath = (k: BookKind, book: number, test: number, skill: Skill, part: number) =>
  `/ielts/practice/${urlKind(k)}/${book}/${test}/${skill}/${part}`;
export const scorePath = (k: BookKind, book: number, test: number) => `/ielts/practice/${urlKind(k)}/${book}/${test}/score`;
export const sectionName = (k: BookKind, book: number, test: number, skill: Skill, part: number) =>
  `${kindLabel(k)} ${book} Test ${test} ${skillLabel[skill]} ${part}`;

// ---- Content ----
export type Paragraph = { label: string; text: string };
export type ScriptLine = { speaker: string; text: string; start?: number };
export type GuideRef = { para: number; quote: string };
export type VocabItem = { word: string; definition: string };
export type Option = { key: string; text: string };
export type Item = { n: number; text: string; options?: Option[] };
export type GroupType = "gap" | "tfng" | "ynng" | "mcq" | "multi" | "match";
export type Group = {
  type: GroupType;
  from: number;
  to: number;
  instructions: string;
  title?: string;
  template?: string;
  imageFile?: string;
  items?: Item[];
  options?: Option[];
  optionsTitle?: string;
  prompt?: string;
};
export type ChartSeries = { name: string; values: number[] };
export type Chart = { type: "line" | "bar" | "pie" | "table"; title: string; unit?: string; xLabel?: string; categories: string[]; series: ChartSeries[] };
export type WritingTask = {
  prompt: string;
  instructions: string;
  minWords: number;
  minutes: number;
  imageFile?: string;
  chart?: Chart;
  sampleTitle?: string;
  sample?: string[];
  sampleBand?: number;
};
export type SpeakingTopic = { title: string; example?: boolean; questions: string[] };
export type CueCard = { topic: string; points: string[]; followUp: string };
export type SpeakingPart = { instructions: string; topics?: SpeakingTopic[]; cue?: CueCard };
export type Section = {
  title: string;
  intro: string;
  paragraphs?: Paragraph[];
  script?: ScriptLine[];
  audioFile?: string;
  groups?: Group[];
  answers?: Record<string, string[]>;
  guide?: Record<string, GuideRef>;
  vocab?: VocabItem[];
  writing?: WritingTask;
  speaking?: SpeakingPart;
};

export type TestInfo = {
  testId: number;
  bookId: number;
  kind: BookKind;
  bookNumber: number;
  bookTitle: string;
  year: number | null;
  testNumber: number;
  title: string;
  published: boolean;
};
export type OutlinePart = { part: number; title: string; from: number; to: number };
export type Outline = Partial<Record<Skill, OutlinePart[]>>;

export type SectionRef = { id: number; skill: Skill; part: number; title: string; published: boolean };
export type LibraryTest = { id: number; bookId: number; number: number; title: string; sections: SectionRef[] };
export type LibraryBook = { id: number; kind: BookKind; number: number; title: string; year: number | null; published: boolean; tests: LibraryTest[] };

export type Note = { para: number; start: number; end: number; note: string; color: "yellow" | "green" | "pink" | "blue" };

export type Criterion = { band: number; comment: string };
export type Correction = { original: string; better: string; why: string };
export type WritingResult = {
  writing: {
    taskResponse: Criterion;
    coherence: Criterion;
    lexical: Criterion;
    grammar: Criterion;
    summary: string;
    strengths: string[];
    improvements: string[];
    corrections: Correction[];
  };
  band: number;
  words: number;
  task: number;
};
export type SpeakingResult = {
  speaking: {
    fluency: Criterion;
    lexical: Criterion;
    grammar: Criterion;
    pronunciation: string;
    summary: string;
    strengths: string[];
    improvements: string[];
    corrections: Correction[];
    answers: { index: number; comment: string; better: string }[];
  };
  band: number;
  part: number;
};
export type Feedback = {
  id: number;
  sectionId: number;
  kind: "writing" | "speaking";
  input: { text?: string; words?: number; responses?: { index: number; transcript: string; seconds: number }[] };
  status: "scoring" | "done" | "failed";
  result: WritingResult | SpeakingResult | null;
  band: number | null;
  error?: string;
  createdAt: string;
  finishedAt: string | null;
};
export type Limits = { used: number; max: number; window: string; available: boolean };

export type SectionPage = {
  test: TestInfo;
  outline: Outline;
  section: { id: number; skill: Skill; part: number; data: Section };
  answers?: Record<string, string>;
  notes?: Note[];
  draft?: string;
  feedback?: Feedback[];
  limits?: Limits;
};

export type MarkResult = { n: number; answer: string; correct: string[]; status: "correct" | "wrong" | "blank" };
export type SkillScore = {
  raw: number | null;
  total: number;
  correct: number;
  wrong: number;
  blank: number;
  band: number | null;
  parts: { part: number; title: string; band: number | null; feedbackId: number | null; sectionId: number }[];
  results?: MarkResult[];
};
export type ScorePage = { test: TestInfo; scores: Record<Skill, SkillScore>; overall: number | null };

export type DictEntry = { word: string; phonetic?: string; meanings: { partOfSpeech: string; definitions: { definition: string; example?: string }[] }[]; notFound?: boolean };
export type WordContext = { sentence: string; source: string; sourceName: string; sectionId: number };
export type CuratedDef = { word: string; definition: string; source: string; sourceName: string; sectionId: number };
export type DictionaryResult = { word: string; entry: DictEntry; curated: CuratedDef[]; contexts: WordContext[] };
export type Starred = { word: string; definition: string; context: string; sectionId: number | null; source: string; sourceName: string; starredAt: string };
export type VocabCard = { word: string; definition: string; context: string; source: string; sourceName: string };

/** Fetch a public IELTS endpoint. */
export async function ieltsPublic<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  const res = await fetch(`/api/ielts${path}`, {
    method: init.method ?? "GET",
    headers: init.body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
    cache: "no-store",
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error ?? "Something went wrong.");
  return data as T;
}

/** Fetch a signed-in IELTS endpoint; signed-out visitors go to the login page. */
export async function ieltsApi<T>(path: string, init: { method?: string; body?: unknown; quiet?: boolean } = {}): Promise<T> {
  return studentApi<T>(path, { ...init, base: "/api/ielts" });
}

// ---- Scoring helpers ----
export const bandText = (b: number | null | undefined) => (b == null ? "–" : b.toFixed(1));
export function bandTone(b: number | null | undefined): "good" | "ok" | "weak" | "none" {
  if (b == null) return "none";
  if (b >= 7) return "good";
  if (b >= 5.5) return "ok";
  return "weak";
}
export const wordCount = (s: string) => (s.trim() ? s.trim().split(/\s+/).length : 0);

// ---- Gap-fill templates ----
// Lines: "# heading", "- bullet", "| a | b |" table rows (first row is the
// header), "=> step" flow-chart boxes, anything else a paragraph. Inline:
// [[n]] is blank n and **text** is bold.
export type Inline = { t: "text"; v: string } | { t: "bold"; v: string } | { t: "blank"; n: number };
export type Block =
  | { kind: "heading"; parts: Inline[] }
  | { kind: "bullet"; parts: Inline[] }
  | { kind: "para"; parts: Inline[] }
  | { kind: "flow"; parts: Inline[] }
  | { kind: "table"; rows: Inline[][][] };

export function parseInline(text: string): Inline[] {
  const out: Inline[] = [];
  const re = /\[\[(\d{1,2})\]\]|\*\*(.+?)\*\*/g;
  let last = 0;
  for (let m = re.exec(text); m; m = re.exec(text)) {
    if (m.index > last) out.push({ t: "text", v: text.slice(last, m.index) });
    if (m[1]) out.push({ t: "blank", n: Number(m[1]) });
    else out.push({ t: "bold", v: m[2] });
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push({ t: "text", v: text.slice(last) });
  return out;
}

export function parseTemplate(template: string): Block[] {
  const blocks: Block[] = [];
  for (const raw of template.split("\n")) {
    const line = raw.trimEnd();
    if (!line.trim()) continue;
    const t = line.trim();
    if (t.startsWith("|")) {
      const cells = t.replace(/^\||\|$/g, "").split("|").map((c) => parseInline(c.trim()));
      const prev = blocks[blocks.length - 1];
      if (prev?.kind === "table") prev.rows.push(cells);
      else blocks.push({ kind: "table", rows: [cells] });
    } else if (t.startsWith("# ")) blocks.push({ kind: "heading", parts: parseInline(t.replace(/^#+\s*/, "")) });
    else if (t.startsWith("- ")) blocks.push({ kind: "bullet", parts: parseInline(t.slice(2)) });
    else if (t.startsWith("=> ")) blocks.push({ kind: "flow", parts: parseInline(t.slice(3)) });
    else blocks.push({ kind: "para", parts: parseInline(t) });
  }
  return blocks;
}

/** Every question number in a section's groups, in order. */
export function numbersOf(groups: Group[] | undefined): number[] {
  const out: number[] = [];
  for (const g of groups ?? []) for (let n = g.from; n <= g.to; n++) out.push(n);
  return out;
}

/** Find where each guide quote sits in its paragraph or line. */
export function guideRanges(guide: Record<string, GuideRef> | undefined, texts: string[]) {
  const byPara: Record<number, { start: number; end: number; n: number }[]> = {};
  for (const [n, g] of Object.entries(guide ?? {})) {
    const text = texts[g.para];
    if (!text || !g.quote) continue;
    const start = text.indexOf(g.quote);
    if (start < 0) continue;
    (byPara[g.para] ??= []).push({ start, end: start + g.quote.length, n: Number(n) });
  }
  return byPara;
}

export function formatClock(sec: number) {
  if (!Number.isFinite(sec) || sec < 0) sec = 0;
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return `${m}:${String(s).padStart(2, "0")}`;
}

/** Mock test lengths, in minutes. */
export const mockMinutes: Partial<Record<Skill, number>> = { listening: 30, reading: 60 };

export type PassagePreview = { title: string; excerpt: string; source: string; name: string };
export type ListeningTry = { sectionId: number; source: string; name: string; lines: ScriptLine[]; hasAudio: boolean; n: number; before: string; after: string };
export type HomeData = { vocab: VocabCard[]; passages: PassagePreview[]; listening: ListeningTry | null };
export type Attempt = TestInfo & { updatedAt: string };
export type MeData = { last: { path: string; label: string; updatedAt: string } | null; attempts: Attempt[] };
