"use client";

import { useEffect, useMemo, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import { AdminApiError, adminApi, type InterviewKindInfo, type Question } from "@/lib/admin";

type Draft = { id?: number; kind: string; category: string; question: string; guidance: string; active: boolean };

export default function QuestionsPage() {
  const [items, setItems] = useState<Question[] | null>(null);
  const [kinds, setKinds] = useState<InterviewKindInfo[]>([]);
  const [kind, setKind] = useState("");
  const [draft, setDraft] = useState<Draft | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [deleting, setDeleting] = useState<Question | null>(null);

  const load = () =>
    adminApi<{ items: Question[]; kinds: InterviewKindInfo[] }>("/questions")
      .then((d) => {
        setItems(d.items);
        setKinds(d.kinds);
        setKind((k) => k || d.kinds[0]?.key || "");
      })
      .catch((e) => setError(e.message));
  useEffect(() => {
    load();
  }, []);

  const current = kinds.find((k) => k.key === kind);
  const grouped = useMemo(() => {
    const out: Record<string, Question[]> = {};
    for (const q of items ?? []) if (q.kind === kind) (out[q.category] ??= []).push(q);
    return out;
  }, [items, kind]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (!draft) return;
    setBusy(true);
    setErrors({});
    try {
      if (draft.id) await adminApi(`/questions/${draft.id}`, { method: "PUT", body: draft });
      else await adminApi("/questions", { method: "POST", body: draft });
      setDraft(null);
      await load();
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setErrors(err.fields);
      else setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setBusy(false);
    }
  }

  async function toggle(q: Question) {
    try {
      await adminApi(`/questions/${q.id}`, { method: "PUT", body: { ...q, active: !q.active } });
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't update.");
    }
  }

  async function remove() {
    if (!deleting) return;
    setBusy(true);
    try {
      await adminApi(`/questions/${deleting.id}`, { method: "DELETE" });
      setDeleting(null);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't delete.");
    } finally {
      setBusy(false);
    }
  }

  const editor = draft && (
    <form className="panel question-editor" onSubmit={save} noValidate>
      <h2>{draft.id ? "Edit question" : "New question"}</h2>
      <div className="form-grid">
        <div className="field">
          <label htmlFor="qk">Interview</label>
          <select id="qk" value={draft.kind} onChange={(e) => setDraft({ ...draft, kind: e.target.value, category: kinds.find((k) => k.key === e.target.value)?.categories[0]?.key ?? "" })}>
            {kinds.map((k) => (
              <option key={k.key} value={k.key}>{k.name}</option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor="qc">Topic</label>
          <select id="qc" value={draft.category} onChange={(e) => setDraft({ ...draft, category: e.target.value })} aria-invalid={!!errors.category}>
            {kinds.find((k) => k.key === draft.kind)?.categories.map((c) => (
              <option key={c.key} value={c.key}>{c.label}</option>
            ))}
          </select>
          {errors.category && <p className="field-error">{errors.category}</p>}
        </div>
      </div>
      <div className="field">
        <label htmlFor="qq">Question</label>
        <textarea id="qq" className="short" value={draft.question} onChange={(e) => setDraft({ ...draft, question: e.target.value })} aria-invalid={!!errors.question} maxLength={400} />
        {errors.question && <p className="field-error">{errors.question}</p>}
      </div>
      <div className="field">
        <label htmlFor="qg">What a strong answer covers</label>
        <textarea id="qg" className="short" value={draft.guidance} onChange={(e) => setDraft({ ...draft, guidance: e.target.value })} aria-invalid={!!errors.guidance} maxLength={600} />
        <p className="hint">Not shown to students. The AI uses it when scoring answers.</p>
        {errors.guidance && <p className="field-error">{errors.guidance}</p>}
      </div>
      <label className="toggle">
        <input type="checkbox" checked={draft.active} onChange={(e) => setDraft({ ...draft, active: e.target.checked })} /> Used in practice sessions
      </label>
      <div className="save-bar">
        <button className="btn btn-primary" disabled={busy}>{busy ? "Saving…" : "Save question"}</button>
        <button type="button" className="btn btn-light" onClick={() => { setDraft(null); setErrors({}); }}>Cancel</button>
      </div>
    </form>
  );

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Interview questions</h1>
          <p>The question bank for student interview practice. Each session picks questions at random, spread across topics.</p>
        </div>
        <button className="btn btn-primary" onClick={() => setDraft({ kind, category: current?.categories[0]?.key ?? "", question: "", guidance: "", active: true })}>
          Add question
        </button>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="tabs" role="tablist">
        {kinds.map((k) => (
          <button key={k.key} role="tab" aria-selected={kind === k.key} className={kind === k.key ? "active" : ""} onClick={() => setKind(k.key)}>
            {k.name} <span className="count">{(items ?? []).filter((q) => q.kind === k.key && q.active).length}</span>
          </button>
        ))}
      </div>
      {editor}
      {!items ? (
        <div className="loading">Loading…</div>
      ) : (
        current?.categories.map((c) => (
          <section key={c.key} className="panel">
            <h2>{c.label}</h2>
            {(grouped[c.key] ?? []).length === 0 ? (
              <p className="muted">No questions in this topic yet.</p>
            ) : (
              <ul className="question-list">
                {grouped[c.key].map((q) => (
                  <li key={q.id} className={q.active ? "" : "inactive"}>
                    <div>
                      <strong>{q.question}</strong>
                      {q.guidance && <span className="sub">{q.guidance}</span>}
                    </div>
                    <div className="row-actions">
                      <button className="link-btn" onClick={() => toggle(q)}>{q.active ? "Turn off" : "Turn on"}</button>
                      <button className="link-btn" onClick={() => { setErrors({}); setDraft({ ...q }); window.scrollTo({ top: 0, behavior: "smooth" }); }}>Edit</button>
                      <button className="link-btn danger" onClick={() => setDeleting(q)}>Delete</button>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        ))
      )}
      {deleting && (
        <ConfirmDialog
          title="Delete this question?"
          message="Past practice sessions keep their copy of the question. To stop using it without deleting it, turn it off instead."
          busy={busy}
          onConfirm={remove}
          onCancel={() => setDeleting(null)}
        />
      )}
    </>
  );
}
