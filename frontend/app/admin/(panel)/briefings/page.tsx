"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import Icon from "@/components/Icon";
import { AdminApiError, adminApi, formatDateTime, type Briefing, type Departure } from "@/lib/admin";
import { shortDay } from "@/lib/departure";

const blank = { title: "", startsAt: "", place: "", notes: "" };
// "YYYY-MM-DDTHH:MM" in Nepal time, for <input type="datetime-local">.
const toLocal = (iso: string) =>
  new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Kathmandu", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })
    .format(new Date(iso))
    .replace(" ", "T");

export default function BriefingsPage() {
  const [items, setItems] = useState<Briefing[] | null>(null);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<number | "new" | null>(null);
  const [form, setForm] = useState(blank);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [open, setOpen] = useState<number | null>(null);
  const [people, setPeople] = useState<Departure[] | null>(null);
  const [deleting, setDeleting] = useState<Briefing | null>(null);
  const [copied, setCopied] = useState(false);

  const load = () =>
    adminApi<{ items: Briefing[] }>("/briefings")
      .then((d) => setItems(d.items))
      .catch((e) => setError(e.message));
  useEffect(() => void load(), []);
  const loadPeople = (id: number) => adminApi<{ departures: Departure[] }>(`/briefings/${id}`).then((d) => setPeople(d.departures));
  useEffect(() => {
    setPeople(null);
    setCopied(false);
    if (open) loadPeople(open).catch((e) => setError(e.message));
  }, [open]);

  function startEdit(b: Briefing | null) {
    setFields({});
    setEditing(b ? b.id : "new");
    setForm(b ? { title: b.title, startsAt: toLocal(b.startsAt), place: b.place, notes: b.notes } : blank);
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setFields({});
    setError("");
    try {
      await adminApi(editing === "new" ? "/briefings" : `/briefings/${editing}`, { method: editing === "new" ? "POST" : "PUT", body: form });
      setEditing(null);
      await load();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  async function attended(d: Departure, on: boolean) {
    try {
      await adminApi(`/departures/${d.id}`, { method: "PATCH", body: { briefingAttended: on } });
      if (open) await loadPeople(open);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't save.");
    }
  }
  async function remove(d: Departure) {
    try {
      await adminApi(`/departures/${d.id}`, { method: "PATCH", body: { briefingId: 0 } });
      if (open) await loadPeople(open);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't save.");
    }
  }

  function copyList() {
    const b = items?.find((x) => x.id === open);
    const lines = (people ?? []).map((d) => `${d.person?.name ?? ""} ${d.person?.phone ?? ""}`.trim());
    navigator.clipboard
      .writeText([b ? `${b.title}, ${formatDateTime(b.startsAt)}${b.place ? `, ${b.place}` : ""}` : "", ...lines].join("\n"))
      .then(() => setCopied(true))
      .catch(() => {});
  }

  const set = (k: keyof typeof blank) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => setForm((f) => ({ ...f, [k]: e.target.value }));
  const now = Date.now();

  return (
    <>
      <Link href="/admin/departures" className="back-link">
        <Icon name="arrowLeft" size={16} /> Departures
      </Link>
      <div className="admin-head">
        <div>
          <h1>Pre-departure briefings</h1>
          <p>Group sessions before students fly. Invite students from the Departures board, then mark who came.</p>
        </div>
        <button className="btn btn-primary" onClick={() => startEdit(null)}>
          Plan a briefing
        </button>
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      {editing !== null && (
        <form className="panel" onSubmit={save}>
          <h2>{editing === "new" ? "New briefing" : "Edit briefing"}</h2>
          <div className="form-row">
            <div className="field">
              <label htmlFor="br-title">Title</label>
              <input id="br-title" value={form.title} onChange={set("title")} placeholder="UK September intake briefing" />
              {fields.title && <span className="field-error">{fields.title}</span>}
            </div>
            <div className="field">
              <label htmlFor="br-at">Date and time (Nepal)</label>
              <input id="br-at" type="datetime-local" value={form.startsAt} onChange={set("startsAt")} />
              {fields.startsAt && <span className="field-error">{fields.startsAt}</span>}
            </div>
          </div>
          <div className="field">
            <label htmlFor="br-place">Place or meeting link</label>
            <input id="br-place" value={form.place} onChange={set("place")} placeholder="Kansas office, or an online meeting link" />
          </div>
          <div className="field">
            <label htmlFor="br-notes">Notes for staff</label>
            <textarea id="br-notes" rows={3} value={form.notes} onChange={set("notes")} placeholder="Who presents, what to bring…" />
          </div>
          <div style={{ display: "flex", gap: "0.5rem" }}>
            <button className="btn btn-primary" disabled={saving}>
              {saving ? "Saving…" : "Save"}
            </button>
            <button type="button" className="btn btn-light" onClick={() => setEditing(null)}>
              Cancel
            </button>
          </div>
        </form>
      )}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Briefing</th>
              <th>When</th>
              <th className="num">Invited</th>
              <th className="num">Came</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {!items ? (
              <tr>
                <td colSpan={5} className="empty">
                  Loading…
                </td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td colSpan={5} className="empty">
                  No briefings yet.
                </td>
              </tr>
            ) : (
              items.map((b) => (
                <tr key={b.id} className={Date.parse(b.startsAt) < now - 86400000 ? "dp-past" : undefined}>
                  <td>
                    <button className="link-btn" onClick={() => setOpen(open === b.id ? null : b.id)} aria-expanded={open === b.id}>
                      {b.title}
                    </button>
                    <span className="sub">{b.place}</span>
                  </td>
                  <td>{formatDateTime(b.startsAt)}</td>
                  <td className="num">{b.invited}</td>
                  <td className="num">{b.attended}</td>
                  <td className="actions">
                    <button className="btn btn-sm btn-light" onClick={() => startEdit(b)}>
                      Edit
                    </button>
                    <button className="btn btn-sm btn-light" onClick={() => setDeleting(b)}>
                      Delete
                    </button>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {open && (
        <section className="panel">
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: "1rem", flexWrap: "wrap" }}>
            <h2>{items?.find((b) => b.id === open)?.title}: who&apos;s coming</h2>
            {people && people.length > 0 && (
              <button className="btn btn-sm btn-light" onClick={copyList}>
                {copied ? "Copied" : "Copy names and phones"}
              </button>
            )}
          </div>
          {!people ? (
            <p className="muted">Loading…</p>
          ) : people.length === 0 ? (
            <p className="muted">
              Nobody invited yet. Tick students on the <Link href="/admin/departures">Departures board</Link> and choose “Add to briefing”.
            </p>
          ) : (
            <ul className="dp-people">
              {people.map((d) => (
                <li key={d.id}>
                  <label>
                    <input type="checkbox" checked={d.briefingAttended} onChange={(e) => attended(d, e.target.checked)} />
                    <span>
                      <Link href={`/admin/departures/${d.id}`}>{d.person?.name || "Name not given"}</Link>
                      <small className="muted">
                        {" "}
                        {[d.country, d.flightDate && `flies ${shortDay(d.flightDate)}`].filter(Boolean).join(" · ")}
                      </small>
                    </span>
                  </label>
                  <button className="link-btn" onClick={() => remove(d)}>
                    Remove
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

      {deleting && (
        <ConfirmDialog
          title="Delete this briefing?"
          message={`“${deleting.title}” will be removed, and its ${deleting.invited} invited students will show as not briefed.`}
          confirmLabel="Delete"
          onCancel={() => setDeleting(null)}
          onConfirm={async () => {
            await adminApi(`/briefings/${deleting.id}`, { method: "DELETE" });
            setDeleting(null);
            if (open === deleting.id) setOpen(null);
            await load();
          }}
        />
      )}
    </>
  );
}
