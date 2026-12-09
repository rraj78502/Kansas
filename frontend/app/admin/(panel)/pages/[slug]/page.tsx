"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import RichText from "@/components/RichText";
import Icon from "@/components/Icon";
import { AdminApiError, adminApi, formatDateTime, type AdminPage } from "@/lib/admin";

export default function PageEditor() {
  const { slug } = useParams<{ slug: string }>();
  const [page, setPage] = useState<AdminPage | null>(null);
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [published, setPublished] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [status, setStatus] = useState<{ ok: boolean; text: string } | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    adminApi<AdminPage>(`/pages/${slug}`)
      .then((p) => {
        setPage(p);
        setTitle(p.title);
        setBody(p.body);
        setPublished(p.published);
      })
      .catch((e) => setStatus({ ok: false, text: e.message }));
  }, [slug]);

  const dirty = !!page && (title !== page.title || body !== page.body || published !== page.published);

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    setStatus(null);
    try {
      const p = await adminApi<AdminPage>(`/pages/${slug}`, { method: "PUT", body: { title, body, published } });
      setPage(p);
      setTitle(p.title);
      setBody(p.body);
      setPublished(p.published);
      setStatus({ ok: true, text: p.published ? "Saved and published." : "Saved as a draft. It isn't on the website." });
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setErrors(err.fields);
      else setStatus({ ok: false, text: err instanceof Error ? err.message : "Couldn't save." });
    } finally {
      setSaving(false);
    }
  }

  const back = (
    <Link href="/admin/pages" className="back-link">
      <Icon name="arrowLeft" size={16} /> All pages
    </Link>
  );
  if (!page)
    return (
      <>
        {back}
        {status ? <div className="alert alert-error">{status.text}</div> : <div className="loading">Loading…</div>}
      </>
    );

  return (
    <form onSubmit={save} noValidate>
      {back}
      <div className="admin-head">
        <div>
          <h1>{page.title}</h1>
          <p>
            {page.published ? (
              <>
                Published at{" "}
                <a href={`/p/${page.slug}`} target="_blank" rel="noopener">
                  /p/{page.slug} ↗
                </a>
              </>
            ) : (
              "Draft: not on the website yet"
            )}
            {page.body && ` · last edited ${formatDateTime(page.updatedAt)}`}
          </p>
        </div>
      </div>
      <div className="editor-grid">
        <section className="panel">
          <div className="field">
            <label htmlFor="title">Title</label>
            <input id="title" value={title} onChange={(e) => setTitle(e.target.value)} aria-invalid={!!errors.title} />
            {errors.title && <p className="field-error">{errors.title}</p>}
          </div>
          <div className="field">
            <label htmlFor="body">Content</label>
            <textarea id="body" value={body} onChange={(e) => setBody(e.target.value)} aria-invalid={!!errors.body} placeholder="Write the page here…" />
            {errors.body && <p className="field-error">{errors.body}</p>}
            <p className="format-help">
              Leave a blank line between paragraphs. <code>## Heading</code> <code>### Smaller heading</code> <code>- list item</code>{" "}
              <code>**bold**</code>. Web addresses become links.
            </p>
          </div>
        </section>
        <section>
          <h2 style={{ fontSize: "0.85rem", textTransform: "uppercase", letterSpacing: "0.06em", color: "var(--a-ink-3)" }}>Preview</h2>
          <div className="preview">{body.trim() ? <RichText text={body} /> : <p className="muted">Start writing to see a preview.</p>}</div>
        </section>
      </div>
      <div className="save-bar">
        <label className="toggle">
          <input type="checkbox" checked={published} onChange={(e) => setPublished(e.target.checked)} />
          Published
        </label>
        <button className="btn btn-primary" disabled={saving || !dirty}>
          {saving ? "Saving…" : "Save"}
        </button>
        <span className={`status${dirty ? " dirty" : ""}`} role="status">
          {status ? <span style={{ color: status.ok ? "#047857" : "#b91c1c", fontWeight: 700 }}>{status.text}</span> : dirty ? "You have unsaved changes" : ""}
        </span>
      </div>
    </form>
  );
}
