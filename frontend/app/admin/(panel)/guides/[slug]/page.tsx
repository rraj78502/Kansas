"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import Icon from "@/components/Icon";
import RichText from "@/components/RichText";
import { AdminApiError, adminApi, formatDateTime, type AdminGuide } from "@/lib/admin";

const empty: AdminGuide = { slug: "", title: "", summary: "", topic: "general", body: "", sources: "", verifiedOn: null, changeNote: "", published: false, createdAt: "", updatedAt: "" };
const slugify = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 80);

export default function GuideEditor() {
  const { slug } = useParams<{ slug: string }>();
  const isNew = slug === "new";
  const router = useRouter();
  const [saved, setSaved] = useState<AdminGuide | null>(isNew ? empty : null);
  const [g, setG] = useState<AdminGuide>(empty);
  const [topics, setTopics] = useState<Record<string, string>>({});
  const [slugTouched, setSlugTouched] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [status, setStatus] = useState<{ ok: boolean; text: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const [confirm, setConfirm] = useState(false);

  useEffect(() => {
    if (isNew) {
      adminApi<{ topics: Record<string, string> }>("/guides").then((d) => setTopics(d.topics)).catch(() => {});
      return;
    }
    adminApi<{ guide: AdminGuide; topics: Record<string, string> }>(`/guides/${slug}`)
      .then((d) => { setSaved(d.guide); setG(d.guide); setTopics(d.topics); })
      .catch((e) => setStatus({ ok: false, text: e.message }));
  }, [slug, isNew]);

  const dirty = !!saved && JSON.stringify({ ...g, verifiedOn: g.verifiedOn || null }) !== JSON.stringify({ ...saved, verifiedOn: saved.verifiedOn || null });
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const set = <K extends keyof AdminGuide>(k: K, v: AdminGuide[K]) => setG((x) => ({ ...x, [k]: v }));

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true); setErrors({}); setStatus(null);
    try {
      const body = { ...g, verifiedOn: g.verifiedOn || null };
      const out = isNew
        ? await adminApi<AdminGuide>("/guides", { method: "POST", body })
        : await adminApi<AdminGuide>(`/guides/${slug}`, { method: "PUT", body });
      setSaved(out); setG(out);
      if (isNew) { router.replace(`/admin/guides/${out.slug}`); return; }
      setStatus({ ok: true, text: out.published ? "Saved and published." : "Saved as a draft." });
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) { setErrors(err.fields); setStatus({ ok: false, text: "Please fix the highlighted fields." }); }
      else setStatus({ ok: false, text: err instanceof Error ? err.message : "Couldn't save." });
    } finally { setSaving(false); }
  }

  async function remove() {
    setSaving(true);
    try {
      await adminApi(`/guides/${slug}`, { method: "DELETE" });
      router.push("/admin/guides");
    } catch (e) {
      setStatus({ ok: false, text: e instanceof Error ? e.message : "Couldn't delete." });
      setSaving(false); setConfirm(false);
    }
  }

  const back = <Link href="/admin/guides" className="back-link"><Icon name="arrowLeft" size={16} /> All guides</Link>;
  if (!saved) return <>{back}{status ? <div className="alert alert-error">{status.text}</div> : <div className="loading">Loading…</div>}</>;
  const err = (k: string) => errors[k] && <p className="field-error">{errors[k]}</p>;
  const today = new Date().toISOString().slice(0, 10);

  return (
    <form onSubmit={save} noValidate>
      {back}
      <div className="admin-head">
        <div>
          <h1>{isNew ? "New guide" : saved.title}</h1>
          <p>
            {isNew ? "Write the guide, add your sources, then publish." : saved.published ? <>Published at <a href={`/guides/${saved.slug}`} target="_blank" rel="noopener">/guides/{saved.slug} ↗</a></> : "Draft: not on the website yet"}
            {!isNew && ` · last edited ${formatDateTime(saved.updatedAt)}`}
          </p>
        </div>
        {!isNew && <button type="button" className="btn btn-light danger" onClick={() => setConfirm(true)}>Delete</button>}
      </div>
      <div className="editor-grid">
        <section className="panel">
          <div className="field">
            <label htmlFor="title">Title</label>
            <input id="title" value={g.title} onChange={(e) => { set("title", e.target.value); if (isNew && !slugTouched) set("slug", slugify(e.target.value)); }} aria-invalid={!!errors.title} />
            {err("title")}
          </div>
          <div className="form-grid">
            <div className="field">
              <label htmlFor="slug">Web address</label>
              <input id="slug" value={g.slug} disabled={!isNew} onChange={(e) => { setSlugTouched(true); set("slug", slugify(e.target.value)); }} aria-invalid={!!errors.slug} />
              <p className="hint">/guides/{g.slug || "…"}{!isNew && " (can't be changed)"}</p>
              {err("slug")}
            </div>
            <div className="field">
              <label htmlFor="topic">Topic</label>
              <select id="topic" value={g.topic} onChange={(e) => set("topic", e.target.value)} aria-invalid={!!errors.topic}>
                {Object.entries(topics).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
              </select>
              {err("topic")}
            </div>
          </div>
          <div className="field">
            <label htmlFor="summary">Summary</label>
            <textarea id="summary" className="short" value={g.summary} onChange={(e) => set("summary", e.target.value)} maxLength={300} aria-invalid={!!errors.summary} />
            <p className="hint">One or two sentences shown in the guide list and search results.</p>
            {err("summary")}
          </div>
          <div className="field">
            <label htmlFor="body">Guide</label>
            <textarea id="body" value={g.body} onChange={(e) => set("body", e.target.value)} aria-invalid={!!errors.body} placeholder="Write the guide here…" />
            <p className="format-help">Leave a blank line between paragraphs. <code>## Heading</code> <code>- list item</code> <code>**bold**</code>. Web addresses become links.</p>
            {err("body")}
          </div>
          <div className="field">
            <label htmlFor="sources">Official sources</label>
            <textarea id="sources" className="short" value={g.sources} onChange={(e) => set("sources", e.target.value)} aria-invalid={!!errors.sources} placeholder="GOV.UK: Student visa | https://www.gov.uk/student-visa" />
            <p className="hint">One per line: <code>Name | https://link</code>.</p>
            {err("sources")}
          </div>
          <div className="form-grid">
            <div className="field">
              <label htmlFor="verified">Sources last checked on</label>
              <div className="inline-field">
                <input id="verified" type="date" value={g.verifiedOn ?? ""} onChange={(e) => set("verifiedOn", e.target.value || null)} aria-invalid={!!errors.verifiedOn} />
                <button type="button" className="btn btn-light" onClick={() => set("verifiedOn", today)}>Today</button>
              </div>
              {err("verifiedOn")}
            </div>
          </div>
          <div className="field">
            <label htmlFor="change">What changed in this update</label>
            <textarea id="change" className="short" value={g.changeNote} onChange={(e) => set("changeNote", e.target.value)} maxLength={400} aria-invalid={!!errors.changeNote} placeholder="e.g. Updated the monthly living cost amounts after the government's change." />
            <p className="hint">Shown at the end of the guide. Leave empty if nothing important changed.</p>
            {err("changeNote")}
          </div>
        </section>
        <section>
          <h2 style={{ fontSize: "0.85rem", textTransform: "uppercase", letterSpacing: "0.06em", color: "var(--a-ink-3)" }}>Preview</h2>
          <div className="preview">{g.body.trim() ? <RichText text={g.body} /> : <p className="muted">Start writing to see a preview.</p>}</div>
        </section>
      </div>
      <div className="save-bar">
        <label className="toggle"><input type="checkbox" checked={g.published} onChange={(e) => set("published", e.target.checked)} /> Published</label>
        <button className="btn btn-primary" disabled={saving || (!dirty && !isNew)}>{saving ? "Saving…" : "Save"}</button>
        <span className={`status${dirty ? " dirty" : ""}`} role="status">
          {status ? <span style={{ color: status.ok ? "#047857" : "#b91c1c", fontWeight: 700 }}>{status.text}</span> : dirty ? "You have unsaved changes" : ""}
        </span>
      </div>
      {confirm && <ConfirmDialog title="Delete this guide?" message="It will be removed from the website straight away." busy={saving} onConfirm={remove} onCancel={() => setConfirm(false)} />}
    </form>
  );
}
