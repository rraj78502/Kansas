"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import PhotoCropper, { type PhotoCropperHandle } from "@/components/admin/PhotoCropper";
import Icon from "@/components/Icon";
import { AdminApiError, adminApi, adminUpload, type AdminStudent } from "@/lib/admin";

type Country = { code: string; name: string };
type ListResponse = { items: AdminStudent[]; countries: Country[] };

const flag = (code: string) => `https://flagcdn.com/w40/${code}.png`;
const initials = (name: string) => {
  const p = name.trim().split(/\s+/);
  return ((p[0]?.[0] ?? "") + (p.length > 1 ? p[p.length - 1][0] : "")).toUpperCase();
};

export default function StudentsPage() {
  const [items, setItems] = useState<AdminStudent[] | null>(null);
  const [countries, setCountries] = useState<Country[]>([]);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<AdminStudent | "new" | null>(null);
  const [removing, setRemoving] = useState<AdminStudent | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    adminApi<ListResponse>("/students")
      .then((r) => {
        setItems(r.items);
        setCountries(r.countries);
      })
      .catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  async function move(index: number, dir: -1 | 1) {
    if (!items) return;
    const next = [...items];
    [next[index], next[index + dir]] = [next[index + dir], next[index]];
    setItems(next);
    try {
      const r = await adminApi<ListResponse>("/students/reorder", { method: "POST", body: { ids: next.map((s) => s.id) } });
      setItems(r.items);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't reorder.");
      load();
    }
  }

  async function togglePublished(s: AdminStudent) {
    try {
      const updated = await adminApi<AdminStudent>(`/students/${s.id}`, {
        method: "PUT",
        body: { name: s.name, country: s.country, course: s.course, photo: s.photo, quote: s.quote, published: !s.published },
      });
      setItems((list) => list!.map((x) => (x.id === s.id ? updated : x)));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't update.");
    }
  }

  async function remove() {
    if (!removing) return;
    setBusy(true);
    try {
      await adminApi(`/students/${removing.id}`, { method: "DELETE" });
      setRemoving(null);
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't delete.");
    } finally {
      setBusy(false);
    }
  }

  const countryName = (code: string) => countries.find((c) => c.code === code)?.name ?? code;
  const shown = items?.filter((s) => s.published).length ?? 0;

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Students</h1>
          <p>The “VISA Granted” success stories on the homepage. {items && `${shown} of ${items.length} shown on the website.`}</p>
        </div>
        <button className="btn btn-primary" onClick={() => setEditing("new")}>
          + Add student
        </button>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {!items ? (
        <div className="loading">Loading…</div>
      ) : items.length === 0 ? (
        <div className="panel empty">No students yet. Add your first success story.</div>
      ) : (
        <div className="student-list">
          {items.map((s, i) => (
            <div key={s.id} className={`student-row${s.published ? "" : " hidden-row"}`}>
              <div className="move">
                <button aria-label={`Move ${s.name} up`} disabled={i === 0} onClick={() => move(i, -1)}>
                  <Icon name="up" size={14} />
                </button>
                <button aria-label={`Move ${s.name} down`} disabled={i === items.length - 1} onClick={() => move(i, 1)}>
                  <Icon name="down" size={14} />
                </button>
              </div>
              {s.photo ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img className="thumb" src={s.photo} alt="" />
              ) : (
                <span className="thumb">{initials(s.name)}</span>
              )}
              <div className="meta">
                <strong>{s.name}</strong>
                <span>
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img className="flag" src={flag(s.country)} alt="" /> {countryName(s.country)}
                  {s.course && <> · {s.course}</>}
                </span>
              </div>
              <label className="toggle" title={s.published ? "Shown on the website" : "Hidden from the website"}>
                <input type="checkbox" checked={s.published} onChange={() => togglePublished(s)} aria-label={`Show ${s.name} on the website`} />
                <span className="muted" style={{ fontSize: "0.82rem", fontWeight: 600 }}>
                  {s.published ? "Shown" : "Hidden"}
                </span>
              </label>
              <div className="actions">
                <button className="btn btn-light btn-sm" onClick={() => setEditing(s)}>
                  Edit
                </button>
                <button className="btn btn-danger btn-sm" onClick={() => setRemoving(s)}>
                  Delete
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {editing && (
        <StudentEditor
          student={editing === "new" ? null : editing}
          countries={countries}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            load();
          }}
        />
      )}
      {removing && (
        <ConfirmDialog
          title="Delete student?"
          message={`${removing.name} will be removed from the website. To keep them but hide them, use the Shown/Hidden switch instead.`}
          busy={busy}
          onConfirm={remove}
          onCancel={() => setRemoving(null)}
        />
      )}
    </>
  );
}

function StudentEditor({
  student,
  countries,
  onClose,
  onSaved,
}: {
  student: AdminStudent | null;
  countries: Country[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const cropper = useRef<PhotoCropperHandle>(null);
  const [name, setName] = useState(student?.name ?? "");
  const [country, setCountry] = useState(student?.country ?? "");
  const [course, setCourse] = useState(student?.course ?? "");
  const [quote, setQuote] = useState(student?.quote ?? "");
  const [published, setPublished] = useState(student?.published ?? true);
  const [removePhoto, setRemovePhoto] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && !saving && onClose();
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose, saving]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    setError("");
    try {
      let photo = removePhoto ? "" : (student?.photo ?? "");
      if (!removePhoto) {
        const blob = await cropper.current?.export();
        if (blob) photo = await adminUpload(blob);
      }
      const body = { name, country, course, photo, quote, published };
      if (student) await adminApi(`/students/${student.id}`, { method: "PUT", body });
      else await adminApi("/students", { method: "POST", body });
      onSaved();
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setErrors(err.fields);
      else setError(err instanceof Error ? err.message : "Couldn't save.");
      setSaving(false);
    }
  }

  return (
    <div className="modal-backdrop" onClick={() => !saving && onClose()}>
      <form className="modal modal-wide" role="dialog" aria-modal="true" aria-labelledby="student-title" onClick={(e) => e.stopPropagation()} onSubmit={save} noValidate>
        <h2 id="student-title">{student ? `Edit ${student.name}` : "Add a student"}</h2>
        {error && <div className="alert alert-error">{error}</div>}
        {removePhoto ? (
          <p className="muted">
            The photo will be removed and the website will show initials.{" "}
            <button type="button" className="link-btn" onClick={() => setRemovePhoto(false)}>
              Undo
            </button>
          </p>
        ) : (
          <>
            <PhotoCropper ref={cropper} initialUrl={student?.photo || undefined} />
            {student?.photo && (
              <button type="button" className="link-btn" style={{ marginBottom: "1rem" }} onClick={() => setRemovePhoto(true)}>
                Remove photo
              </button>
            )}
          </>
        )}
        {errors.photo && <p className="field-error">{errors.photo}</p>}
        <div className="field">
          <label htmlFor="s-name">
            Name <span className="req">*</span>
          </label>
          <input id="s-name" value={name} onChange={(e) => setName(e.target.value)} autoFocus={!student} aria-invalid={!!errors.name} />
          {errors.name && <p className="field-error">{errors.name}</p>}
        </div>
        <div className="form-row">
          <div className="field">
            <label htmlFor="s-country">
              Country <span className="req">*</span>
            </label>
            <select id="s-country" value={country} onChange={(e) => setCountry(e.target.value)} aria-invalid={!!errors.country}>
              <option value="">Choose…</option>
              {countries.map((c) => (
                <option key={c.code} value={c.code}>
                  {c.name}
                </option>
              ))}
            </select>
            {errors.country && <p className="field-error">{errors.country}</p>}
          </div>
          <div className="field">
            <label htmlFor="s-course">Course</label>
            <input id="s-course" value={course} onChange={(e) => setCourse(e.target.value)} placeholder="e.g. Master in Information Technology" />
            {errors.course && <p className="field-error">{errors.course}</p>}
          </div>
        </div>
        <div className="field">
          <label htmlFor="s-quote">What the student said (optional)</label>
          <textarea id="s-quote" rows={3} maxLength={600} value={quote} onChange={(e) => setQuote(e.target.value)} aria-invalid={!!errors.quote} />
          <p className="hint">Only the student&apos;s real words, with their permission. Shown on the website and to search engines as a review.</p>
          {errors.quote && <p className="field-error">{errors.quote}</p>}
        </div>
        <label className="toggle">
          <input type="checkbox" checked={published} onChange={(e) => setPublished(e.target.checked)} />
          Show on the website
        </label>
        <div className="modal-actions">
          <button type="button" className="btn btn-light" onClick={onClose} disabled={saving}>
            Cancel
          </button>
          <button className="btn btn-primary" disabled={saving}>
            {saving ? "Saving…" : student ? "Save changes" : "Add student"}
          </button>
        </div>
      </form>
    </div>
  );
}
