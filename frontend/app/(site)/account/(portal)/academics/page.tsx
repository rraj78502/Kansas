"use client";

import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import {
  type Academics,
  completeness,
  emptyQualification,
  type EnglishTest,
  type EnglishTestKey,
  englishTests,
  levels,
  type LevelKey,
  type Qualification,
  skills,
  statusLabels,
  testExpiry,
} from "@/lib/academics";
import { formatDay, studentApi, StudentApiError } from "@/lib/student";

// The form keeps every value as text and converts on save.
type QualForm = Record<keyof Qualification, string>;
type TestForm = Record<keyof EnglishTest, string>;
type Form = { levels: Record<LevelKey, QualForm>; tests: TestForm[]; gaps: string };

const numericQual: (keyof Qualification)[] = ["startYear", "endYear", "gpa", "percent", "years", "backlogs"];
const numericTest: (keyof EnglishTest)[] = ["overall", "listening", "reading", "writing", "speaking"];

const text = (v: unknown) => (v == null ? "" : String(v));
const toQualForm = (q: Qualification | null): QualForm =>
  Object.fromEntries(Object.entries(q ?? emptyQualification()).map(([k, v]) => [k, text(v)])) as QualForm;
const toTestForm = (t: EnglishTest): TestForm => Object.fromEntries(Object.entries(t).map(([k, v]) => [k, text(v)])) as TestForm;
const toForm = (a: Academics): Form => ({
  levels: { see: toQualForm(a.see), plus2: toQualForm(a.plus2), bachelor: toQualForm(a.bachelor), master: toQualForm(a.master) },
  tests: a.englishTests.map(toTestForm),
  gaps: a.gaps,
});

const num = (v: string) => (v.trim() === "" ? null : Number(v));
function fromForm(f: Form) {
  const qual = (q: QualForm) => {
    if (!q.status) return null;
    const out: Record<string, unknown> = { ...q };
    for (const k of numericQual) out[k] = num(q[k]);
    return out;
  };
  return {
    see: qual(f.levels.see),
    plus2: qual(f.levels.plus2),
    bachelor: qual(f.levels.bachelor),
    master: qual(f.levels.master),
    englishTests: f.tests.map((t) => {
      const out: Record<string, unknown> = { ...t };
      for (const k of numericTest) out[k] = num(t[k]);
      return out;
    }),
    gaps: f.gaps,
  };
}

const newTest = (): TestForm => ({ test: "ielts_ukvi", name: "", status: "taken", date: "", overall: "", listening: "", reading: "", writing: "", speaking: "" });

export default function AcademicsPage() {
  const [form, setForm] = useState<Form | null>(null);
  const [saved, setSaved] = useState<Academics | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [loadError, setLoadError] = useState("");

  useEffect(() => {
    studentApi<{ academics: Academics }>("/academics")
      .then((d) => {
        setSaved(d.academics);
        setForm(toForm(d.academics));
      })
      .catch((e) => setLoadError(e instanceof Error ? e.message : "Couldn't load your record."));
  }, []);

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  if (loadError) return <div className="alert alert-error">{loadError}</div>;
  if (!form) return <div className="loading">Loading…</div>;

  const update = (next: Form) => {
    setForm(next);
    setDirty(true);
    setStatus("");
  };
  const setLevel = (key: LevelKey, field: keyof Qualification, value: string) =>
    update({ ...form, levels: { ...form.levels, [key]: { ...form.levels[key], [field]: value } } });
  const setTest = (i: number, field: keyof EnglishTest, value: string) =>
    update({ ...form, tests: form.tests.map((t, j) => (j === i ? { ...t, [field]: value } : t)) });

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setStatus("");
    try {
      const d = await studentApi<{ academics: Academics }>("/academics", { method: "PUT", body: fromForm(form!) });
      setSaved(d.academics);
      setForm(toForm(d.academics));
      setErrors({});
      setDirty(false);
      setStatus("Saved.");
    } catch (err) {
      if (err instanceof StudentApiError) {
        setErrors(err.fields);
        setStatus(err.message);
        const first = Object.keys(err.fields)[0];
        if (first) document.getElementById(`f-${first}`)?.focus();
      } else setStatus("Couldn't save. Try again.");
    } finally {
      setBusy(false);
    }
  }

  const err = (key: string) => errors[key] && <span className="field-error">{errors[key]}</span>;
  const progress = completeness(saved ?? { see: null, plus2: null, bachelor: null, master: null, englishTests: [], gaps: "", updatedAt: null });

  return (
    <div className="acad">
      <h1>Academic record</h1>
      <p className="muted-text">
        To study a bachelor&apos;s abroad you need SEE and +2 (or equivalent). For a master&apos;s you also need a bachelor&apos;s degree. Add each level you have
        passed or are studying, with the grades on your transcript. Our counsellors use this to shortlist universities whose entry requirements you meet. Only
        you and our counsellors can see it.
      </p>

      <ol className="acad-path" aria-label="Your path">
        {levels.map((l) => {
          const st = form.levels[l.key].status;
          return (
            <li key={l.key} className={st ? `on st-${st}` : ""}>
              <a href={`#lvl-${l.key}`}>
                <span className="acad-dot">{st === "completed" ? <Icon name="check" size={14} /> : null}</span>
                <strong>{l.short}</strong>
                <small>{st ? statusLabels[st as keyof typeof statusLabels] : l.key === "master" ? "If any" : "Not added"}</small>
              </a>
            </li>
          );
        })}
        <li className={form.tests.length ? "on st-completed" : ""}>
          <a href="#lvl-english">
            <span className="acad-dot">{form.tests.length ? <Icon name="check" size={14} /> : null}</span>
            <strong>English test</strong>
            <small>{form.tests.length ? `${form.tests.length} added` : "Not added"}</small>
          </a>
        </li>
      </ol>
      <p className="acad-progress">
        {progress.done} of {progress.total} main sections saved{saved?.updatedAt && <> · last updated {formatDay(saved.updatedAt)}</>}
      </p>

      <form onSubmit={save} noValidate>
        {levels.map((l) => {
          const q = form.levels[l.key];
          const id = (f: string) => `f-${l.key}.${f}`;
          const input = (f: keyof Qualification, label: string, props: React.InputHTMLAttributes<HTMLInputElement> = {}, hint?: string) => (
            <label>
              {label}
              <input id={id(f)} value={q[f]} onChange={(e) => setLevel(l.key, f, e.target.value)} aria-invalid={!!errors[`${l.key}.${f}`]} {...props} />
              {hint && <small>{hint}</small>}
              {err(`${l.key}.${f}`)}
            </label>
          );
          const year = { type: "number", inputMode: "numeric" as const, min: 1980, max: 2035, placeholder: "AD, e.g. 2023" };
          return (
            <fieldset key={l.key} id={`lvl-${l.key}`} className="acad-card">
              <legend>
                <Icon name="graduation" size={18} /> {l.title}
              </legend>
              <p className="acad-about">{l.about}</p>
              <label className="acad-status">
                Status
                <select id={id("status")} value={q.status} onChange={(e) => setLevel(l.key, "status", e.target.value)}>
                  <option value="">{l.key === "master" ? "Not applicable" : "Not added yet"}</option>
                  {Object.entries(statusLabels).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
                </select>
                {err(`${l.key}.status`)}
              </label>
              {q.status && (
                <div className="acad-grid">
                  <label>
                    {l.boardLabel}
                    <select id={id("board")} value={q.board} onChange={(e) => setLevel(l.key, "board", e.target.value)} aria-invalid={!!errors[`${l.key}.board`]}>
                      <option value="">Choose…</option>
                      {l.boards.map(([k, v]) => (
                        <option key={k} value={k}>
                          {v}
                        </option>
                      ))}
                    </select>
                    {err(`${l.key}.board`)}
                  </label>
                  {input("institution", l.institutionLabel, { maxLength: 150 })}
                  {l.programmeLabel && (
                    <label>
                      {l.programmeLabel}
                      <input
                        id={id("programme")}
                        value={q.programme}
                        onChange={(e) => setLevel(l.key, "programme", e.target.value)}
                        list={`dl-${l.key}`}
                        maxLength={150}
                        placeholder={l.programmeHint}
                      />
                      <datalist id={`dl-${l.key}`}>
                        {l.programmeSuggestions?.map((s) => <option key={s} value={s} />)}
                      </datalist>
                    </label>
                  )}
                  {input("startYear", "Started", year)}
                  {input("endYear", q.status === "completed" ? "Passed in" : "Finishes in", year, "Year in AD. 2080 BS is about 2023 AD.")}
                  {l.degree && input("years", "Course length (years)", { type: "number", inputMode: "numeric", min: 1, max: 6 }, "Nepali bachelor's are 3 or 4 years.")}
                  {input("gpa", q.status === "completed" ? "GPA / CGPA (out of 4)" : "GPA so far (out of 4)", { type: "number", inputMode: "decimal", step: 0.01, min: 0, max: 4 })}
                  {input("percent", "Percentage", { type: "number", inputMode: "decimal", step: 0.01, min: 0, max: 100 }, "If your marksheet shows one.")}
                  {input("result", "Grade or division", { maxLength: 60, placeholder: l.key === "plus2" ? "e.g. A, First division, AAB" : "e.g. First division, Distinction" })}
                  {l.englishGrade && input("englishGrade", "Grade in English", { maxLength: 20, placeholder: "e.g. B+ or 3.2" }, "Some universities waive IELTS for a good English grade.")}
                  {l.degree && input("backlogs", "Back papers / re-sits", { type: "number", inputMode: "numeric", min: 0, max: 60 }, "Total, including cleared ones.")}
                  <label className="acad-wide">
                    Notes
                    <textarea
                      id={id("notes")}
                      rows={2}
                      value={q.notes}
                      onChange={(e) => setLevel(l.key, "notes", e.target.value)}
                      maxLength={1000}
                      placeholder="Anything else: subjects, re-exams, grading scale if not out of 4…"
                    />
                    {err(`${l.key}.notes`)}
                  </label>
                </div>
              )}
            </fieldset>
          );
        })}

        <fieldset id="lvl-english" className="acad-card">
          <legend>
            <Icon name="chat" size={18} /> English tests
          </legend>
          <p className="acad-about">Add tests you have taken or booked. Most universities and UK visas accept results for two years from the test date.</p>
          {errors.englishTests && <span className="field-error">{errors.englishTests}</span>}
          {form.tests.map((t, i) => {
            const scale = englishTests[t.test as EnglishTestKey] ?? englishTests.other;
            const k = (f: string) => `englishTests.${i}.${f}`;
            const score = (f: keyof EnglishTest, label: string, max: number) => (
              <label>
                {label}
                <input
                  id={`f-${k(f)}`}
                  type="number"
                  inputMode="decimal"
                  min={scale.min}
                  max={max}
                  step={scale.step || "any"}
                  value={t[f]}
                  onChange={(e) => setTest(i, f, e.target.value)}
                  aria-invalid={!!errors[k(f)]}
                />
                {err(k(f))}
              </label>
            );
            const exp = testExpiry({ status: t.status, date: t.date } as EnglishTest);
            return (
              <div key={i} className="acad-test">
                <div className="acad-grid">
                  <label>
                    Test
                    <select id={`f-${k("test")}`} value={t.test} onChange={(e) => setTest(i, "test", e.target.value)}>
                      {Object.entries(englishTests).map(([key, v]) => (
                        <option key={key} value={key}>
                          {v.label}
                        </option>
                      ))}
                    </select>
                    {err(k("test"))}
                  </label>
                  {t.test === "other" && (
                    <label>
                      Test name
                      <input id={`f-${k("name")}`} value={t.name} onChange={(e) => setTest(i, "name", e.target.value)} maxLength={60} aria-invalid={!!errors[k("name")]} />
                      {err(k("name"))}
                    </label>
                  )}
                  <label>
                    Status
                    <select id={`f-${k("status")}`} value={t.status} onChange={(e) => setTest(i, "status", e.target.value)}>
                      <option value="taken">Taken</option>
                      <option value="booked">Booked</option>
                    </select>
                  </label>
                  <label>
                    {t.status === "booked" ? "Test date" : "Taken on"}
                    <input id={`f-${k("date")}`} type="date" value={t.date} onChange={(e) => setTest(i, "date", e.target.value)} aria-invalid={!!errors[k("date")]} />
                    {exp && <small className={exp.expired ? "acad-expired" : ""}>{exp.expired ? "Expired" : "Valid until about"} {formatDay(exp.date.toISOString())}</small>}
                    {err(k("date"))}
                  </label>
                </div>
                {t.status === "taken" && (
                  <div className="acad-scores">
                    {score("overall", "Overall", scale.max)}
                    {skills.map((s) => score(s, s[0].toUpperCase() + s.slice(1), scale.secMax))}
                  </div>
                )}
                <button type="button" className="link-btn acad-remove" onClick={() => update({ ...form, tests: form.tests.filter((_, j) => j !== i) })}>
                  <Icon name="x" size={14} /> Remove this test
                </button>
              </div>
            );
          })}
          {form.tests.length < 6 && (
            <button type="button" className="btn btn-light" onClick={() => update({ ...form, tests: [...form.tests, newTest()] })}>
              Add an English test
            </button>
          )}
        </fieldset>

        <fieldset className="acad-card">
          <legend>
            <Icon name="briefcase" size={18} /> Gaps and work experience
          </legend>
          <p className="acad-about">
            Visa officers and universities ask about any year you weren&apos;t studying. Say what you did, for example a job, a course, or family reasons, with dates.
          </p>
          <label>
            <span className="sr-only">Gaps and work experience</span>
            <textarea
              id="f-gaps"
              rows={4}
              value={form.gaps}
              onChange={(e) => update({ ...form, gaps: e.target.value })}
              maxLength={3000}
              placeholder="e.g. 2024–2025: worked as an accounts assistant at ABC Traders, Kathmandu."
              aria-invalid={!!errors.gaps}
            />
            {err("gaps")}
          </label>
        </fieldset>

        <div className="acad-save">
          <button className="btn btn-primary" disabled={busy}>
            {busy ? "Saving…" : "Save academic record"}
          </button>
          {status && <span role="status">{status}</span>}
          {dirty && !status && <span className="muted-text">Unsaved changes</span>}
        </div>
      </form>
    </div>
  );
}
