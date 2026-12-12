"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import Icon from "@/components/Icon";
import RichText from "@/components/RichText";
import { AdminApiError, adminApi, adminUpload, formatDateTime, shrinkImage, type AdminBlogPost } from "@/lib/admin";

const empty: AdminBlogPost = {
  id: 0,
  slug: "",
  title: "",
  summary: "",
  metaDescription: "",
  body: "",
  image: "",
  imageAlt: "",
  tags: [],
  published: false,
  publishedAt: null,
  createdAt: "",
  updatedAt: "",
};
const slugify = (s: string) =>
  s
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 80);

/** Formatting buttons that wrap or prefix the selected text in the textarea. */
const tools: { label: string; title: string; apply: (sel: string) => string; block?: boolean }[] = [
  { label: "H2", title: "Section heading", apply: (s) => `## ${s || "Heading"}`, block: true },
  { label: "H3", title: "Smaller heading", apply: (s) => `### ${s || "Heading"}`, block: true },
  { label: "B", title: "Bold", apply: (s) => `**${s || "bold text"}**` },
  { label: "• List", title: "Bulleted list", apply: (s) => (s || "Item").split("\n").map((l) => `- ${l}`).join("\n"), block: true },
  { label: "1. List", title: "Numbered list", apply: (s) => (s || "Item").split("\n").map((l, i) => `${i + 1}. ${l}`).join("\n"), block: true },
  { label: "Link", title: "Link", apply: (s) => `[${s || "link text"}](https://)` },
];

export default function BlogEditor() {
  const { id } = useParams<{ id: string }>();
  const isNew = id === "new";
  const router = useRouter();
  const [saved, setSaved] = useState<AdminBlogPost | null>(isNew ? empty : null);
  const [p, setP] = useState<AdminBlogPost>(empty);
  const [tagText, setTagText] = useState("");
  const [slugTouched, setSlugTouched] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [status, setStatus] = useState<{ ok: boolean; text: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const body = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (isNew) return;
    adminApi<AdminBlogPost>(`/blog/${id}`)
      .then((d) => {
        setSaved(d);
        setP(d);
        setTagText(d.tags.join(", "));
      })
      .catch((e) => setStatus({ ok: false, text: e.message }));
  }, [id, isNew]);

  const current = { ...p, tags: tagText.split(",").map((t) => t.trim()).filter(Boolean) };
  const dirty = !!saved && JSON.stringify(current) !== JSON.stringify(saved);
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const set = <K extends keyof AdminBlogPost>(k: K, v: AdminBlogPost[K]) => setP((x) => ({ ...x, [k]: v }));

  function format(t: (typeof tools)[number]) {
    const el = body.current;
    if (!el) return;
    const { selectionStart: a, selectionEnd: b, value } = el;
    let text = t.apply(value.slice(a, b));
    if (t.block) {
      if (a > 0 && value[a - 1] !== "\n") text = "\n\n" + text;
      if (b < value.length && value[b] !== "\n") text += "\n\n";
    }
    const next = value.slice(0, a) + text + value.slice(b);
    set("body", next);
    requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(a + text.length, a + text.length);
    });
  }

  async function upload(file: File) {
    setUploading(true);
    setErrors(({ image: _, ...rest }) => rest);
    try {
      const url = await adminUpload(await shrinkImage(file), "featured.jpg");
      set("image", url);
    } catch (e) {
      setErrors((x) => ({ ...x, image: e instanceof Error ? e.message : "Upload failed." }));
    } finally {
      setUploading(false);
    }
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    setStatus(null);
    try {
      const out = isNew
        ? await adminApi<AdminBlogPost>("/blog", { method: "POST", body: current })
        : await adminApi<AdminBlogPost>(`/blog/${id}`, { method: "PUT", body: current });
      setSaved(out);
      setP(out);
      setTagText(out.tags.join(", "));
      if (isNew) {
        router.replace(`/admin/blog/${out.id}`);
        return;
      }
      setStatus({ ok: true, text: out.published ? "Saved and published." : "Saved as a draft." });
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) {
        setErrors(err.fields);
        setStatus({ ok: false, text: "Please fix the highlighted fields." });
      } else setStatus({ ok: false, text: err instanceof Error ? err.message : "Couldn't save." });
    } finally {
      setSaving(false);
    }
  }

  async function remove() {
    setSaving(true);
    try {
      await adminApi(`/blog/${id}`, { method: "DELETE" });
      router.push("/admin/blog");
    } catch (e) {
      setStatus({ ok: false, text: e instanceof Error ? e.message : "Couldn't delete." });
      setSaving(false);
      setConfirm(false);
    }
  }

  const back = (
    <Link href="/admin/blog" className="back-link">
      <Icon name="arrowLeft" size={16} /> All posts
    </Link>
  );
  if (!saved)
    return (
      <>
        {back}
        {status ? <div className="alert alert-error">{status.text}</div> : <div className="loading">Loading…</div>}
      </>
    );
  const err = (k: string) => errors[k] && <p className="field-error">{errors[k]}</p>;
  const words = p.body.trim() ? p.body.trim().split(/\s+/).length : 0;

  return (
    <form onSubmit={save} noValidate>
      {back}
      <div className="admin-head">
        <div>
          <h1>{isNew ? "New blog post" : saved.title}</h1>
          <p>
            {isNew ? (
              "Write the post, add a featured image and tags, then publish."
            ) : saved.published ? (
              <>
                Published at{" "}
                <a href={`/blog/${saved.slug}`} target="_blank" rel="noopener">
                  /blog/{saved.slug} ↗
                </a>
              </>
            ) : (
              "Draft: not on the website yet"
            )}
            {!isNew && ` · last edited ${formatDateTime(saved.updatedAt)}`}
          </p>
        </div>
        {!isNew && (
          <button type="button" className="btn btn-light danger" onClick={() => setConfirm(true)}>
            Delete
          </button>
        )}
      </div>
      <div className="editor-grid">
        <section className="panel">
          <div className="field">
            <label htmlFor="title">Title</label>
            <input
              id="title"
              value={p.title}
              onChange={(e) => {
                set("title", e.target.value);
                if (isNew && !slugTouched) set("slug", slugify(e.target.value));
              }}
              aria-invalid={!!errors.title}
            />
            {err("title")}
          </div>
          <div className="field">
            <label htmlFor="slug">Web address</label>
            <input
              id="slug"
              value={p.slug}
              onChange={(e) => {
                setSlugTouched(true);
                set("slug", slugify(e.target.value));
              }}
              aria-invalid={!!errors.slug}
            />
            <p className="hint">
              /blog/{p.slug || "…"}
              {saved.published && " · changing this breaks links people have shared"}
            </p>
            {err("slug")}
          </div>
          <div className="field">
            <label htmlFor="summary">Summary</label>
            <textarea id="summary" className="short" value={p.summary} onChange={(e) => set("summary", e.target.value)} maxLength={300} aria-invalid={!!errors.summary} />
            <p className="hint">Shown under the title and on the blog list.</p>
            {err("summary")}
          </div>
          <div className="field">
            <label htmlFor="meta">Meta description</label>
            <textarea id="meta" className="short" value={p.metaDescription} onChange={(e) => set("metaDescription", e.target.value)} maxLength={170} aria-invalid={!!errors.metaDescription} />
            <p className="hint">
              What Google shows under the link. {p.metaDescription.length}/155 characters
              {p.metaDescription.length > 155 && " (Google may cut it short)"}. Empty uses the summary.
            </p>
            {err("metaDescription")}
          </div>
          <div className="field">
            <span className="label">Featured image</span>
            {p.image ? (
              <div className="featured-preview">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={p.image} alt={p.imageAlt || "Featured image preview"} />
                <button type="button" className="btn btn-light btn-sm" onClick={() => set("image", "")}>
                  Remove image
                </button>
              </div>
            ) : (
              <label className="btn btn-light upload-btn">
                {uploading ? "Uploading…" : "Choose image"}
                <input type="file" accept="image/jpeg,image/png" hidden disabled={uploading} onChange={(e) => e.target.files?.[0] && upload(e.target.files[0])} />
              </label>
            )}
            <p className="hint">JPEG or PNG. Wide images (16:9) look best. Also used when the post is shared on Facebook or WhatsApp.</p>
            {err("image")}
          </div>
          {p.image && (
            <div className="field">
              <label htmlFor="alt">Image description (alt text)</label>
              <input id="alt" value={p.imageAlt} onChange={(e) => set("imageAlt", e.target.value)} maxLength={200} aria-invalid={!!errors.imageAlt} placeholder="e.g. Students walking on a university campus in Manchester" />
              <p className="hint">Read out by screen readers and used by Google Images.</p>
              {err("imageAlt")}
            </div>
          )}
          <div className="field">
            <label htmlFor="tags">Tags</label>
            <input id="tags" value={tagText} onChange={(e) => setTagText(e.target.value)} aria-invalid={!!errors.tags} placeholder="uk, student visa, ielts" />
            <p className="hint">Separate with commas. Readers can filter the blog by tag.</p>
            {err("tags")}
          </div>
          <div className="field">
            <label htmlFor="body">Post</label>
            <div className="md-toolbar" role="toolbar" aria-label="Formatting">
              {tools.map((t) => (
                <button key={t.label} type="button" className="btn btn-light btn-sm" title={t.title} onClick={() => format(t)}>
                  {t.label}
                </button>
              ))}
              <span className="muted">{words} words</span>
            </div>
            <textarea id="body" ref={body} className="tall" value={p.body} onChange={(e) => set("body", e.target.value)} aria-invalid={!!errors.body} placeholder="Write the post here…" />
            <p className="format-help">
              Leave a blank line between paragraphs. <code>## Heading</code> <code>### Smaller heading</code> <code>- list item</code> <code>**bold**</code>{" "}
              <code>[text](https://…)</code>
            </p>
            {err("body")}
          </div>
        </section>
        <section>
          <h2 style={{ fontSize: "0.85rem", textTransform: "uppercase", letterSpacing: "0.06em", color: "var(--a-ink-3)" }}>Preview</h2>
          <div className="preview">{p.body.trim() ? <RichText text={p.body} /> : <p className="muted">Start writing to see a preview.</p>}</div>
        </section>
      </div>
      <div className="save-bar">
        <label className="toggle">
          <input type="checkbox" checked={p.published} onChange={(e) => set("published", e.target.checked)} /> Published
        </label>
        <button className="btn btn-primary" disabled={saving || uploading || (!dirty && !isNew)}>
          {saving ? "Saving…" : "Save"}
        </button>
        <span className={`status${dirty ? " dirty" : ""}`} role="status">
          {status ? <span style={{ color: status.ok ? "#047857" : "#b91c1c", fontWeight: 700 }}>{status.text}</span> : dirty ? "You have unsaved changes" : ""}
        </span>
      </div>
      {confirm && (
        <ConfirmDialog title="Delete this post?" message="It will be removed from the website straight away." busy={saving} onConfirm={remove} onCancel={() => setConfirm(false)} />
      )}
    </form>
  );
}
