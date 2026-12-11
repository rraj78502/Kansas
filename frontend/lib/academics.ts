// A student's academic record: the levels a Nepali student passes on the way
// to postgraduate study, plus English tests and gaps. Shared by the student
// portal and the admin view.

export type QualStatus = "" | "completed" | "studying" | "awaiting";

export type Qualification = {
  status: QualStatus;
  board: string;
  institution: string;
  programme: string;
  startYear: number | null;
  endYear: number | null;
  gpa: number | null;
  percent: number | null;
  result: string;
  englishGrade: string;
  years: number | null;
  backlogs: number | null;
  notes: string;
};

export type EnglishTestKey = "ielts" | "ielts_ukvi" | "pte" | "toefl" | "duolingo" | "other";

export type EnglishTest = {
  test: EnglishTestKey;
  name: string;
  status: "taken" | "booked";
  date: string;
  overall: number | null;
  listening: number | null;
  reading: number | null;
  writing: number | null;
  speaking: number | null;
};

export type LevelKey = "see" | "plus2" | "bachelor" | "master";

export type Academics = {
  see: Qualification | null;
  plus2: Qualification | null;
  bachelor: Qualification | null;
  master: Qualification | null;
  englishTests: EnglishTest[];
  gaps: string;
  updatedAt: string | null;
};

export const emptyQualification = (): Qualification => ({
  status: "",
  board: "",
  institution: "",
  programme: "",
  startYear: null,
  endYear: null,
  gpa: null,
  percent: null,
  result: "",
  englishGrade: "",
  years: null,
  backlogs: null,
  notes: "",
});

export const emptyAcademics = (): Academics => ({
  see: null,
  plus2: null,
  bachelor: null,
  master: null,
  englishTests: [],
  gaps: "",
  updatedAt: null,
});

export const statusLabels: Record<Exclude<QualStatus, "">, string> = {
  completed: "Completed",
  studying: "Studying now",
  awaiting: "Waiting for results",
};

const universities: [string, string][] = [
  ["tu", "Tribhuvan University (TU)"],
  ["ku", "Kathmandu University (KU)"],
  ["pokhara", "Pokhara University (PoU)"],
  ["purbanchal", "Purbanchal University"],
  ["mwu", "Mid-West University"],
  ["fwu", "Far-Western University"],
  ["afu", "Agriculture and Forestry University"],
  ["nou", "Nepal Open University"],
  ["lbu", "Lumbini Buddhist University"],
  ["rju", "Rajarshi Janak University"],
  ["nsu", "Nepal Sanskrit University"],
  ["bpkihs", "B.P. Koirala Institute of Health Sciences"],
  ["pahs", "Patan Academy of Health Sciences"],
  ["foreign", "Foreign university (incl. affiliated colleges in Nepal)"],
  ["other", "Other"],
];

/** The levels in order, with what each is called in Nepal and what it opens up. */
export const levels: {
  key: LevelKey;
  title: string;
  short: string;
  about: string;
  boardLabel: string;
  boards: [string, string][];
  institutionLabel: string;
  programmeLabel?: string;
  programmeHint?: string;
  programmeSuggestions?: string[];
  englishGrade?: boolean;
  degree?: boolean;
}[] = [
  {
    key: "see",
    title: "SEE (Grade 10)",
    short: "SEE",
    about: "Secondary Education Examination, or SLC before 2017. Needed for +2 and asked for in every UK and Australian application.",
    boardLabel: "Exam",
    boards: [
      ["neb", "SEE (NEB), 2017 onwards"],
      ["slc", "SLC, before 2017"],
      ["cbse", "CBSE / ICSE (India), Class 10"],
      ["igcse", "IGCSE / O Level"],
      ["other", "Other"],
    ],
    institutionLabel: "School",
    englishGrade: true,
  },
  {
    key: "plus2",
    title: "+2 (Grade 11–12) or equivalent",
    short: "+2",
    about: "Higher secondary: NEB +2, A Levels, or a 3-year CTEVT diploma. This is what universities look at for a bachelor's or foundation year.",
    boardLabel: "Qualification",
    boards: [
      ["neb", "+2 (NEB)"],
      ["hseb", "+2 (HSEB), before 2017"],
      ["alevel", "A Levels (Cambridge)"],
      ["ctevt", "Diploma (CTEVT, 3 years)"],
      ["cbse", "CBSE / ISC (India), Class 12"],
      ["ib", "International Baccalaureate"],
      ["other", "Other"],
    ],
    institutionLabel: "School or college",
    programmeLabel: "Stream or subject",
    programmeHint: "e.g. Science, Management, Humanities",
    programmeSuggestions: ["Science", "Management", "Humanities", "Education", "Law", "Computer Science", "Hotel Management"],
    englishGrade: true,
  },
  {
    key: "bachelor",
    title: "Bachelor's degree",
    short: "Bachelor's",
    about: "Needed for a master's. Many UK universities accept 3-year Nepali degrees for some courses only, so the course length matters.",
    boardLabel: "University",
    boards: universities,
    institutionLabel: "College",
    programmeLabel: "Degree",
    programmeHint: "e.g. BBS, BBA, BSc CSIT, BE Civil",
    programmeSuggestions: ["BBS", "BBA", "BBM", "BIM", "BSc CSIT", "BCA", "BIT", "BSc", "BE", "BA", "BEd", "BHM", "BSc Nursing", "MBBS", "LLB"],
    degree: true,
  },
  {
    key: "master",
    title: "Master's degree",
    short: "Master's",
    about: "Only if you have one or are studying for one, for example before a PhD or a second master's.",
    boardLabel: "University",
    boards: universities,
    institutionLabel: "College",
    programmeLabel: "Degree",
    programmeHint: "e.g. MBS, MBA, MSc",
    programmeSuggestions: ["MBS", "MBA", "MSc", "MA", "ME", "MEd", "MPH", "MIT"],
    degree: true,
  },
];

export const englishTests: Record<EnglishTestKey, { label: string; min: number; max: number; secMax: number; step: number }> = {
  ielts: { label: "IELTS Academic", min: 0, max: 9, secMax: 9, step: 0.5 },
  ielts_ukvi: { label: "IELTS for UKVI (Academic)", min: 0, max: 9, secMax: 9, step: 0.5 },
  pte: { label: "PTE Academic", min: 10, max: 90, secMax: 90, step: 1 },
  toefl: { label: "TOEFL iBT", min: 0, max: 120, secMax: 30, step: 1 },
  duolingo: { label: "Duolingo English Test", min: 10, max: 160, secMax: 160, step: 5 },
  other: { label: "Other", min: 0, max: 1000, secMax: 1000, step: 0 },
};

export const skills = ["listening", "reading", "writing", "speaking"] as const;

export const boardName = (level: LevelKey, code: string) => levels.find((l) => l.key === level)?.boards.find(([k]) => k === code)?.[1] ?? "";

/** "GPA 3.25 · 78%" style summary of a qualification's result. */
export function gradeText(q: Qualification) {
  return [q.gpa != null && `GPA ${q.gpa}`, q.percent != null && `${q.percent}%`, q.result].filter(Boolean).join(" · ");
}

export function testName(t: EnglishTest) {
  return t.test === "other" ? t.name || "Other test" : englishTests[t.test]?.label ?? t.test;
}

/** IELTS and most tests are accepted for two years from the test date. */
export function testExpiry(t: EnglishTest): { date: Date; expired: boolean } | null {
  if (t.status !== "taken" || !t.date) return null;
  const d = new Date(t.date + "T00:00:00");
  d.setFullYear(d.getFullYear() + 2);
  return { date: d, expired: d.getTime() < Date.now() };
}

/** How much of the record is filled in, for a progress line. */
export function completeness(a: Academics) {
  const done = [a.see, a.plus2].filter((q) => q && q.status).length + (a.bachelor?.status ? 1 : 0) + (a.englishTests.length > 0 ? 1 : 0);
  return { done, total: 4 };
}

/** Values for the admin course finder's student check. */
export function courseFinderProfile(a: Academics) {
  const s = (v: number | null | undefined) => (v == null ? "" : String(v));
  const ielts = a.englishTests
    .filter((t) => (t.test === "ielts" || t.test === "ielts_ukvi") && t.status === "taken" && t.overall != null)
    .sort((x, y) => (y.overall ?? 0) - (x.overall ?? 0))[0];
  const bands = ielts ? skills.map((k) => ielts[k]).filter((v): v is number => v != null) : [];
  const years = a.bachelor?.years;
  return {
    plus2Percent: s(a.plus2?.percent),
    plus2Gpa: s(a.plus2?.gpa),
    bachelorPercent: s(a.bachelor?.percent),
    bachelorGpa: s(a.bachelor?.gpa),
    bachelorYears: (years === 3 || years === 4 ? String(years) : "") as "" | "3" | "4",
    ieltsOverall: s(ielts?.overall),
    ieltsMin: bands.length === 4 ? String(Math.min(...bands)) : "",
  };
}
