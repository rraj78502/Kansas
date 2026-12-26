"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import Icon from "@/components/Icon";
import { StudentApiError, studentApi } from "@/lib/student";

type DocFile = { id: number; fileName: string; sizeBytes: number; createdAt: string; byStaff: boolean; locked: boolean };
type Doc = { typeId: number; name: string; help: string; maxFiles: number; stage: string; required: boolean; note: string; status: string; reason: string; files: DocFile[] };
type Req = { id: number; dueOn: string; text: string; documents: string[]; typeIds: number[] };
type App = { id: number; service: string; country: string; university: string; stage: string; stageKey: string; checklist: boolean; items: Doc[]; requests: Req[] };
type DocType = { id: number; name: string; help: string };
type Resp = { applications: App[]; types: DocType[]; uploadsReady: boolean };

const path = ["documents", "applied", "offer", "deposit", "cas_coe", "visa_lodged", "visa_granted", "ready_to_fly", "departed"];
const stageWords: Record<string, string> = {
  documents: "Now",
  applied: "After you apply",
  offer: "When you get your offer",
  deposit: "When you pay your deposit",
  cas_coe: "For your visa",
  visa_lodged: "If the visa office asks",
  visa_granted: "After your visa",
  ready_to_fly: "Before you fly",
  departed: "After you land",
};
const statusWords: Record<string, { label: string; tone: string }> = {
  missing: { label: "Needed", tone: "todo" },
  uploaded: { label: "We're checking it", tone: "wait" },
  approved: { label: "Approved", tone: "ok" },
  rejected: { label: "Please send a new copy", tone: "bad" },
  not_needed: { label: "Not needed", tone: "off" },
};
const size = (n: number) => (n < 1048576 ? `${Math.max(1, Math.round(n / 1024))} KB` : `${(n / 1048576).toFixed(1)} MB`);

async function studentUpload(typeId: number, file: File) {
  const fd = new FormData();
  fd.append("typeId", String(typeId));
  fd.append("file", file);
  let res: Response;
  try {
    res = await fetch("/api/student/documents", { method: "POST", credentials: "same-origin", headers: { "X-Requested-With": "kansas-student" }, body: fd });
  } catch {
    throw new Error("Can't reach the server. Check your connection.");
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.fields?.file ?? data.fields?.typeId ?? data.error ?? "Upload failed.");
}

export default function DocumentsPage() {
  const [data, setData] = useState<Resp | null>(null);
  const [error, setError] = useState("");
  const [note, setNote] = useState("");

  const load = () =>
    studentApi<Resp>("/documents")
      .then(setData)
      .catch((e) => setError(e.message));
  useEffect(() => void load(), []);

  async function upload(typeId: number, files: FileList | null) {
    if (!files?.length) return;
    setError("");
    setNote("");
    try {
      for (const f of Array.from(files)) await studentUpload(typeId, f);
      setNote("Uploaded. Your counsellor will check it soon.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Upload failed.");
    }
    await load();
  }
  async function remove(f: DocFile) {
    if (!window.confirm(`Remove ${f.fileName}?`)) return;
    try {
      await studentApi(`/documents/${f.id}`, { method: "DELETE" });
      await load();
    } catch (e) {
      setError(e instanceof StudentApiError ? e.message : "Couldn't remove it.");
    }
  }

  if (!data) return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;
  const apps = data.applications;

  return (
    <div className="sd-page">
      <h1>My documents</h1>
      <p className="muted-text">
        Upload what your counsellor needs, straight from your phone: a clear photo or a PDF. Only you and Kansas staff can see your files.
      </p>
      {!data.uploadsReady && <div className="alert alert-info">Uploading isn&apos;t switched on yet. Please send documents to your counsellor for now.</div>}
      {error && (
        <div className="alert alert-error" role="alert">
          {error}
        </div>
      )}
      {note && (
        <div className="alert alert-success" role="status">
          {note}
        </div>
      )}

      {apps.length === 0 && (
        <div className="account-card">
          <p className="muted-text">
            Your document list appears here once your counsellor starts an application for you. <Link href="/tools/document-checklist">See the visa document checklist</Link> to
            get ready.
          </p>
        </div>
      )}

      {apps.map((a) => {
        const at = path.indexOf(a.stageKey);
        const needed = a.items.filter(
          (d) => d.status === "rejected" || (d.status === "missing" && d.required && d.stage !== "" && path.indexOf(d.stage) <= at),
        );
        const groups = [...new Set(a.items.map((d) => d.stage))];
        return (
          <section key={a.id} className="account-card sd-app">
            <h2>{[a.university, a.country].filter(Boolean).join(", ") || a.service}</h2>
            <p className="muted-text">
              {a.service} · {a.stage}
              {needed.length > 0 && (
                <>
                  {" · "}
                  <strong className="sd-needed">{needed.length} to send now</strong>
                </>
              )}
            </p>
            {a.requests.map((r) => (
              <div key={r.id} className="sd-request" role="note">
                <strong>The visa office asked for more information. Deadline: {new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long" }).format(new Date(r.dueOn + "T00:00:00"))}</strong>
                {r.text && <p>{r.text}</p>}
                {r.documents.length > 0 && <p>Please upload: {r.documents.join(", ")}. They are marked below.</p>}
              </div>
            ))}
            {!a.checklist && a.items.length === 0 && <p className="muted-text">Your counsellor will tell you which documents to send.</p>}
            {groups.map((g) => {
              const later = g && path.indexOf(g) > at;
              return (
                <div key={g || "other"} className="sd-group">
                  <h3>
                    {g ? stageWords[g] ?? g : "Other documents"}
                    {later && <small className="muted-text"> · later, but you can send them early</small>}
                  </h3>
                  <ul className="sd-list">
                    {a.items
                      .filter((d) => d.stage === g)
                      .map((d) => {
                        const st = statusWords[d.status] ?? statusWords.missing;
                        return (
                          <li key={d.typeId} className={`sd-item sd-${st.tone}`}>
                            <div className="sd-row">
                              <div>
                                <strong>{d.name}</strong>
                                {!d.required && d.stage && <em className="muted-text"> (if it applies)</em>}
                                {(d.note || d.help) && <small className="sd-help">{d.note || d.help}</small>}
                              </div>
                              <span className={`sd-badge sd-b-${st.tone}`}>{st.label}</span>
                            </div>
                            {d.status === "rejected" && d.reason && (
                              <p className="sd-reason">
                                <Icon name="help" size={14} /> {d.reason}
                              </p>
                            )}
                            {d.files.length > 0 && (
                              <ul className="sd-files">
                                {d.files.map((f) => (
                                  <li key={f.id}>
                                    <a href={`/api/student/documents/${f.id}`} download>
                                      {f.fileName}
                                    </a>
                                    <small className="muted-text">
                                      {" "}
                                      {size(f.sizeBytes)}
                                      {f.byStaff && " · added by Kansas"}
                                    </small>
                                    {!f.locked && (
                                      <button className="sd-x" onClick={() => remove(f)} aria-label={`Remove ${f.fileName}`}>
                                        Remove
                                      </button>
                                    )}
                                  </li>
                                ))}
                              </ul>
                            )}
                            {data.uploadsReady && d.status !== "approved" && d.status !== "not_needed" && d.files.length < d.maxFiles && (
                              <Upload label={d.files.length ? "Add another file" : "Upload"} onFiles={(f) => upload(d.typeId, f)} />
                            )}
                          </li>
                        );
                      })}
                  </ul>
                </div>
              );
            })}
          </section>
        );
      })}

      {apps.length > 0 && data.uploadsReady && data.types.length > 0 && <OtherUpload types={data.types} onUpload={upload} />}
      <p className="muted-text sd-foot">PDF, JPG, PNG or iPhone photos, up to 15 MB each. Make sure every page is clear and nothing is cut off.</p>
    </div>
  );
}

function Upload({ label, onFiles }: { label: string; onFiles: (f: FileList | null) => Promise<void> }) {
  const ref = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  return (
    <>
      <input
        ref={ref}
        type="file"
        accept="application/pdf,image/jpeg,image/png,image/heic,.heic"
        multiple
        hidden
        onChange={async (e) => {
          setBusy(true);
          await onFiles(e.target.files);
          setBusy(false);
          if (ref.current) ref.current.value = "";
        }}
      />
      <button type="button" className="btn btn-sm btn-primary sd-up" disabled={busy} onClick={() => ref.current?.click()}>
        <Icon name="up" size={14} /> {busy ? "Uploading…" : label}
      </button>
    </>
  );
}

function OtherUpload({ types, onUpload }: { types: DocType[]; onUpload: (t: number, f: FileList | null) => Promise<void> }) {
  const [t, setT] = useState("");
  return (
    <section className="account-card sd-other">
      <h2>Send something else</h2>
      <p className="muted-text">If your counsellor asked for a document that isn&apos;t listed above.</p>
      <div className="sd-other-row">
        <select aria-label="Which document" value={t} onChange={(e) => setT(e.target.value)}>
          <option value="">Which document is it?</option>
          {types.map((x) => (
            <option key={x.id} value={x.id}>
              {x.name}
            </option>
          ))}
        </select>
        {t && <Upload label="Upload" onFiles={(f) => onUpload(Number(t), f).then(() => setT(""))} />}
      </div>
    </section>
  );
}
