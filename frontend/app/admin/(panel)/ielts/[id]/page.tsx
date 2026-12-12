"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import SectionPreview from "@/components/ielts/SectionPreview";
import { AdminApiError, adminApi } from "@/lib/admin";
import { kindLabel, partCount, partWord, type Section, sectionPath, type Skill, skillLabel, skills, type TestInfo } from "@/lib/ielts";

type AdminSection = { id: number; skill: Skill; part: number; data: Section; published: boolean; updatedBy: string; updatedAt: string; problems: Record<string, string> | null };
type FileItem = { id: string; name: string; complete: boolean };
type DraftJob = { status: "running" | "done" | "failed"; section?: Section; problems?: Record<string, string>; error?: string };

const blank: Record<Skill, Section> = {
  listening: { title: "", intro: "", script: [{ speaker: "WOMAN", text: "" }], groups: [], answers: {}, guide: {} },
  reading: { title: "", intro: "", paragraphs: [{ label: "A", text: "" }], groups: [], answers: {}, guide: {}, vocab: [] },
  writing: { title: "", intro: "", writing: { prompt: "", instructions: "", minWords: 150, minutes: 20, sample: [] } },
  speaking: { title: "", intro: "", speaking: { instructions: "", topics: [] } },
};

export default function IeltsTestEditor() {
  const { id } = useParams<{ id: string }>();
  const [test, setTest] = useState<TestInfo | null>(null);
  const [sections, setSections] = useState<AdminSection[]>([]);
  const [aiAvailable, setAiAvailable] = useState(false);
  const [skill, setSkill] = useState<Skill>("listening");
  const [part, setPart] = useState(1);
  const [text, setText] = useState("");
  const [dirty, setDirty] = useState(false);
  const [published, setPublished] = useState(false);
  const [problems, setProblems] = useState<Record<string, string> | null>(null);
  const [parseError, setParseError] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [tab, setTab] = useState<"json" | "preview">("json");
  const [files, setFiles] = useState<FileItem[]>([]);
  const [deleting, setDeleting] = useState(false);
  const [ai, setAi] = useState({ topic: "", notes: "" });
  const [job, setJob] = useState<{ id: string; status: string } | null>(null);
  const importRef = useRef<HTMLInputElement>(null);

  const current = sections.find((s) => s.skill === skill && s.part === part);

  async function load() {
    try {
      const d = await adminApi<{ test: TestInfo; sections: AdminSection[]; aiAvailable: boolean }>(`/ielts/tests/${id}`);
      setTest(d.test);
      setSections(d.sections);
      setAiAvailable(d.aiAvailable);
      return d.sections;
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't load the test.");
      return null;
    }
  }
  useEffect(() => {
    load();
    adminApi<{ items: FileItem[] }>("/files")
      .then((d) => setFiles(d.items.filter((f) => f.complete && /\.(mp3|m4a|ogg|wav|webm|png|jpe?g|webp|gif|svg)$/i.test(f.name))))
      .catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  // Show the chosen section in the editor.
  useEffect(() => {
    const s = sections.find((x) => x.skill === skill && x.part === part);
    setText(JSON.stringify(s ? s.data : blank[skill], null, 2));
    setPublished(s?.published ?? false);
    setProblems(s?.problems ?? null);
    setDirty(false);
    setParseError("");
    setNotice("");
    // Only when switching sections, not after every save.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [skill, part, sections.length === 0]);

  const parsed = useMemo(() => {
    try {
      return JSON.parse(text) as Section;
    } catch {
      return null;
    }
  }, [text]);

  function pick(s: Skill, p: number) {
    if (dirty && !window.confirm("Discard unsaved changes to this section?")) return;
    setSkill(s);
    setPart(p);
  }

  async function save(publish: boolean) {
    setError("");
    setNotice("");
    let data: Section;
    try {
      data = JSON.parse(text);
      setParseError("");
    } catch (e) {
      setParseError(e instanceof Error ? e.message : "This isn't valid JSON.");
      return;
    }
    setBusy(true);
    try {
      const saved = await adminApi<AdminSection>(`/ielts/tests/${id}/sections/${skill}/${part}`, { method: "PUT", body: { data, published: publish } });
      setSections((l) => [...l.filter((x) => !(x.skill === skill && x.part === part)), saved]);
      setProblems(saved.problems);
      setPublished(saved.published);
      setText(JSON.stringify(saved.data, null, 2));
      setDirty(false);
      setNotice(publish ? "Saved and published." : "Saved as a draft.");
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) {
        setProblems(err.fields);
        setError(err.message);
      } else setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!current) return;
    setBusy(true);
    try {
      await adminApi(`/ielts/sections/${current.id}`, { method: "DELETE" });
      setSections((l) => l.filter((x) => x.id !== current.id));
      setText(JSON.stringify(blank[skill], null, 2));
      setPublished(false);
      setProblems(null);
      setDirty(false);
      setDeleting(false);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't delete.");
    } finally {
      setBusy(false);
    }
  }

  function exportAll() {
    const body = { sections: sections.map((s) => ({ skill: s.skill, part: s.part, data: s.data, published: s.published })) };
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([JSON.stringify(body, null, 2)], { type: "application/json" }));
    a.download = `ielts-${test?.kind ?? "test"}-${test?.bookNumber ?? ""}-test-${test?.testNumber ?? ""}.json`;
    a.click();
    URL.revokeObjectURL(a.href);
  }

  async function importFile(f: File) {
    setError("");
    setNotice("");
    let body: unknown;
    try {
      body = JSON.parse(await f.text());
    } catch {
      setError("That file isn't valid JSON.");
      return;
    }
    if (!window.confirm("Import replaces the sections in the file. Continue?")) return;
    setBusy(true);
    try {
      await adminApi(`/ielts/tests/${id}/import`, { method: "POST", body });
      const fresh = await load();
      const s = fresh?.find((x) => x.skill === skill && x.part === part);
      setText(JSON.stringify(s ? s.data : blank[skill], null, 2));
      setPublished(s?.published ?? false);
      setProblems(s?.problems ?? null);
      setDirty(false);
      setNotice("Imported.");
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setProblems(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't import.");
    } finally {
      setBusy(false);
      if (importRef.current) importRef.current.value = "";
    }
  }

  function setMedia(field: "audioFile" | "imageFile", fileId: string) {
    if (!parsed) return;
    const next: Section = JSON.parse(JSON.stringify(parsed));
    if (field === "audioFile") next.audioFile = fileId || undefined;
    else if (next.writing) next.writing.imageFile = fileId || undefined;
    setText(JSON.stringify(next, null, 2));
    setDirty(true);
  }

  // ---- AI draft ----
  async function startDraft(e: React.FormEvent) {
    e.preventDefault();
    if (!test) return;
    if (dirty && !window.confirm("The draft will replace what is in the editor (not saved until you save). Continue?")) return;
    setError("");
    try {
      const d = await adminApi<{ id: string; status: string }>("/ielts/draft", { method: "POST", body: { kind: test.kind, skill, part, topic: ai.topic, notes: ai.notes } });
      setJob(d);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't start the draft.");
    }
  }
  useEffect(() => {
    if (!job || job.status !== "running") return;
    const t = setInterval(async () => {
      try {
        const d = await adminApi<DraftJob>(`/ielts/draft/${job.id}`);
        if (d.status === "running") return;
        setJob({ id: job.id, status: d.status });
        if (d.status === "done" && d.section) {
          setText(JSON.stringify(d.section, null, 2));
          setProblems(d.problems ?? null);
          setDirty(true);
          setTab("preview");
          setNotice("Draft ready. Check every question and answer, then save.");
        } else setError(d.error || "The draft failed. Try again.");
      } catch (err) {
        setJob(null);
        setError(err instanceof Error ? err.message : "Lost the draft.");
      }
    }, 4000);
    return () => clearInterval(t);
  }, [job]);

  if (!test) return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;

  const media = files.filter((f) => (skill === "listening" ? /\.(mp3|m4a|ogg|wav|webm)$/i : /\.(png|jpe?g|webp|gif|svg)$/i).test(f.name));
  const mediaValue = skill === "listening" ? (parsed?.audioFile ?? "") : (parsed?.writing?.imageFile ?? "");

  return (
    <>
      <div className="admin-head">
        <div>
          <p className="crumbs">
            <Link href="/admin/ielts">IELTS tests</Link> / {test.bookTitle}
          </p>
          <h1>
            {kindLabel(test.kind)} {test.bookNumber}, Test {test.testNumber}
          </h1>
          <p>Each section is JSON in the format the student pages use. Drafts can be saved with problems; publishing needs a complete, valid section.</p>
        </div>
        <div className="row-actions">
          <button className="btn btn-light" onClick={exportAll} disabled={sections.length === 0}>Export JSON</button>
          <button className="btn btn-light" onClick={() => importRef.current?.click()} disabled={busy}>Import JSON</button>
          <input ref={importRef} type="file" accept="application/json,.json" hidden onChange={(e) => e.target.files?.[0] && importFile(e.target.files[0])} />
        </div>
      </div>

      <div className="ielts-sections" role="tablist" aria-label="Sections">
        {skills.map((s) => (
          <div key={s} className="ielts-sec-row">
            <span>{skillLabel[s]}</span>
            {[...Array(partCount[s])].map((_, i) => {
              const sec = sections.find((x) => x.skill === s && x.part === i + 1);
              const state = !sec ? "empty" : sec.published ? "live" : sec.problems && Object.keys(sec.problems).length ? "problem" : "draft";
              return (
                <button
                  key={i}
                  role="tab"
                  aria-selected={skill === s && part === i + 1}
                  className={`ielts-sec ${state}${skill === s && part === i + 1 ? " active" : ""}`}
                  onClick={() => pick(s, i + 1)}
                  title={sec ? sec.data.title || "Untitled" : "Empty"}
                >
                  {partWord[s]} {i + 1}
                  <small>{state === "empty" ? "Empty" : state === "live" ? "Published" : state === "problem" ? "Needs work" : "Draft"}</small>
                </button>
              );
            })}
          </div>
        ))}
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {notice && <div className="alert alert-ok">{notice}</div>}

      <section className="panel">
        <div className="panel-head">
          <h2>
            {skillLabel[skill]} {partWord[skill]} {part}
            {current && (
              <span className="panel-meta">
                {" "}
                · {current.updatedBy ? `last saved by ${current.updatedBy}` : "built-in content"}, {new Date(current.updatedAt).toLocaleString("en-GB")}
              </span>
            )}
          </h2>
          <div className="tabs compact" role="tablist">
            <button role="tab" aria-selected={tab === "json"} className={tab === "json" ? "active" : ""} onClick={() => setTab("json")}>JSON</button>
            <button role="tab" aria-selected={tab === "preview"} className={tab === "preview" ? "active" : ""} onClick={() => setTab("preview")}>Preview</button>
          </div>
        </div>

        {(skill === "listening" || skill === "writing") && (
          <div className="field ielts-media">
            <label htmlFor="media">{skill === "listening" ? "Recording" : "Task picture"} (from Files)</label>
            <select id="media" value={mediaValue} onChange={(e) => setMedia(skill === "listening" ? "audioFile" : "imageFile", e.target.value)} disabled={!parsed}>
              <option value="">{skill === "listening" ? "None: students hear a computer voice reading the script" : "None"}</option>
              {media.map((f) => (
                <option key={f.id} value={f.id}>{f.name}</option>
              ))}
              {mediaValue && !media.some((f) => f.id === mediaValue) && <option value={mediaValue}>{mediaValue} (not found)</option>}
            </select>
            <p className="hint">Upload on the <Link href="/admin/files">Files</Link> page first. Group pictures (maps, plans) go in a group&apos;s &quot;imageFile&quot;.</p>
          </div>
        )}

        {tab === "json" ? (
          <>
            <textarea
              className="ielts-json"
              value={text}
              onChange={(e) => {
                setText(e.target.value);
                setDirty(true);
              }}
              spellCheck={false}
              aria-label="Section JSON"
              aria-invalid={!parsed}
            />
            {!parsed && <p className="field-error">{parseError || "This isn't valid JSON yet."}</p>}
          </>
        ) : parsed ? (
          <div className="ielts-preview">
            <SectionPreview skill={skill} data={parsed} mediaBase="/api/admin/ielts/media/" />
          </div>
        ) : (
          <p className="field-error">Fix the JSON to see a preview.</p>
        )}

        {problems && Object.keys(problems).length > 0 && (
          <div className="alert alert-warn">
            <strong>Problems to fix before publishing</strong>
            <ul>
              {Object.entries(problems).map(([k, v]) => (
                <li key={k}><code>{k}</code>: {v}</li>
              ))}
            </ul>
          </div>
        )}

        <div className="save-bar">
          <button className="btn btn-primary" disabled={busy || !parsed} onClick={() => save(true)}>{busy ? "Saving…" : "Save and publish"}</button>
          <button className="btn btn-light" disabled={busy || !parsed} onClick={() => save(false)}>{published ? "Unpublish and save draft" : "Save draft"}</button>
          {current?.published && test.published && (
            <a className="btn btn-light" href={sectionPath(test.kind, test.bookNumber, test.testNumber, skill, part)} target="_blank" rel="noreferrer">View as student</a>
          )}
          {current && <button className="btn btn-danger" onClick={() => setDeleting(true)} disabled={busy}>Delete section</button>}
          {dirty && <span className="panel-meta">Unsaved changes</span>}
        </div>
      </section>

      <section className="panel">
        <h2>Draft with AI</h2>
        <p className="panel-desc">
          Writes a first draft of this section in the IELTS format. It is never published automatically: read every line, check each answer against the text, and
          edit before saving.
        </p>
        {!aiAvailable ? (
          <p className="muted">AI isn&apos;t set up on this server (no API key).</p>
        ) : (
          <form onSubmit={startDraft}>
            <div className="form-grid">
              <div className="field">
                <label htmlFor="ai-topic">Topic</label>
                <input id="ai-topic" value={ai.topic} onChange={(e) => setAi({ ...ai, topic: e.target.value })} maxLength={200} placeholder={skill === "listening" && part === 1 ? "Booking a community sports course" : "Urban beekeeping"} />
              </div>
              <div className="field">
                <label htmlFor="ai-notes">Notes (optional)</label>
                <input id="ai-notes" value={ai.notes} onChange={(e) => setAi({ ...ai, notes: e.target.value })} maxLength={1000} placeholder="Question types to use, level, anything to avoid" />
              </div>
            </div>
            <div className="save-bar">
              <button className="btn btn-primary" disabled={!ai.topic.trim() || job?.status === "running"}>
                {job?.status === "running" ? "Drafting… (1–2 minutes)" : "Draft this section"}
              </button>
            </div>
          </form>
        )}
      </section>

      <details className="panel ielts-format">
        <summary><strong>Format reference</strong></summary>
        <ul>
          <li><code>groups[].type</code>: gap, tfng, ynng, mcq, multi, match. Each group covers questions <code>from</code>–<code>to</code>.</li>
          <li>Gap templates: <code>[[7]]</code> is blank 7; lines starting <code>#</code> are headings, <code>-</code> bullets, <code>|</code> table rows (first row is the header), <code>=&gt;</code> flow-chart boxes; <code>**bold**</code>.</li>
          <li><code>answers</code>: <code>{`{"7": ["library", "the library"]}`}</code>, every accepted form. For multi groups give the letters for each number.</li>
          <li><code>guide</code>: <code>{`{"7": {"para": 2, "quote": "exact words"}}`}</code>, the paragraph (or script line) index from 0 and words copied exactly.</li>
          <li>Listening <code>script</code>: lines of <code>{`{"speaker": "WOMAN", "text": "…", "start": 12.5}`}</code>; start (seconds) only when there is a recording.</li>
          <li>Writing Task 1 <code>chart</code>: type line, bar, pie or table, with categories and series values.</li>
          <li>
            Writing Task 1 <code>process</code> (instead of a chart): a title and 3–12 <code>stages</code>, each with a <code>label</code> and an optional
            short <code>note</code>; <code>cycle: true</code> for a life cycle.
          </li>
          <li>
            Map or plan labelling without a picture: a <code>match</code> group with a <code>plan</code>: <code>width</code> and <code>height</code> in grid
            units, <code>places</code> with x, y, w, h and either a <code>label</code> (landmark) or a <code>letter</code> (an answer), optional{" "}
            <code>kind</code> green, water or entrance; <code>paths</code> as lists of points (road or footpath); <code>north: true</code> for an arrow.
            Every option letter must be on the plan; give options with empty text.
          </li>
        </ul>
      </details>

      {deleting && (
        <ConfirmDialog
          title="Delete this section?"
          message="Students lose their notes and feedback for it. Their answers for other parts stay."
          busy={busy}
          onConfirm={remove}
          onCancel={() => setDeleting(false)}
        />
      )}
    </>
  );
}
