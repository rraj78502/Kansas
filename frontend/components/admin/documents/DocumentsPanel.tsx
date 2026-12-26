"use client";

import { useEffect, useRef, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import Icon from "@/components/Icon";
import {
  AdminApiError,
  adminApi,
  adminUploadDocument,
  can,
  docStatusLabels,
  formatBytes,
  formatDateTime,
  stageLabel,
  type AppDocument,
  type AppDocuments,
  type DocStatus,
  type DocumentType,
} from "@/lib/admin";

type Resp = { documents: AppDocuments; uploadsReady: boolean };

/** What an application needs, the person's files, and review actions. */
export default function DocumentsPanel({ applicationId, onChange }: { applicationId: number; onChange?: () => void }) {
  const { user } = useAdmin();
  const view = can(user, "documents.view");
  const manage = can(user, "documents.manage");
  const [data, setData] = useState<Resp | null>(null);
  const [types, setTypes] = useState<DocumentType[]>([]);
  const [error, setError] = useState("");
  const [asking, setAsking] = useState<{ doc: AppDocument; status: DocStatus } | null>(null);
  const [extraType, setExtraType] = useState("");

  const load = () =>
    adminApi<Resp>(`/applications/${applicationId}/documents`)
      .then(setData)
      .catch((e) => setError(e.message));
  useEffect(() => {
    void load();
    if (manage) adminApi<{ items: DocumentType[] }>("/document-types").then((d) => setTypes(d.items.filter((t) => t.active))).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [applicationId]);

  async function setStatus(doc: AppDocument, status: DocStatus, reason = "") {
    setError("");
    try {
      setData(await adminApi<Resp>(`/applications/${applicationId}/documents/${doc.typeId}`, { method: "PUT", body: { status, reason } }));
      setAsking(null);
      onChange?.();
    } catch (e) {
      if (e instanceof AdminApiError && e.fields.reason) throw e;
      setError(e instanceof Error ? e.message : "Couldn't save.");
    }
  }
  async function upload(typeId: number, files: FileList | null) {
    if (!files?.length) return;
    setError("");
    try {
      for (const f of Array.from(files)) await adminUploadDocument(`/applications/${applicationId}/documents`, { typeId: String(typeId) }, f);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Upload failed.");
    }
    await load();
    onChange?.();
  }
  async function remove(id: number) {
    if (!window.confirm("Remove this file? This can't be undone.")) return;
    try {
      await adminApi(`/documents/${id}`, { method: "DELETE" });
      await load();
      onChange?.();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't remove it.");
    }
  }

  if (!data) return <section className="panel">{error ? <div className="alert alert-error">{error}</div> : <p className="muted">Loading documents…</p>}</section>;
  const d = data.documents;
  const required = d.items.filter((i) => i.required);
  const done = required.filter((i) => i.status === "approved" || i.status === "not_needed").length;
  const groups: { stage: string; items: AppDocument[] }[] = [];
  for (const it of d.items) {
    const g = groups.find((x) => x.stage === it.stage);
    if (g) g.items.push(it);
    else groups.push({ stage: it.stage, items: [it] });
  }

  return (
    <section className="panel ad-panel">
      <div className="ad-head">
        <h2>Documents</h2>
        {required.length > 0 && (
          <span className={`badge ${done === required.length ? "ad-ok" : "ad-todo"}`}>
            {done} of {required.length} required done
          </span>
        )}
      </div>
      {d.checklistId ? (
        <p className="muted">
          {d.checklistName}
          {d.sourceUrl && (
            <>
              {" · "}
              <a href={d.sourceUrl} target="_blank" rel="noopener noreferrer">
                official source
              </a>
            </>
          )}
          . Required documents must be approved before the application moves past their stage.
        </p>
      ) : (
        <p className="muted">
          No active checklist for this country, so nothing is required yet. {can(user, "settings.manage") && <a href="/admin/document-checklists">Set one up</a>}
        </p>
      )}
      {!data.uploadsReady && <div className="alert alert-info">Uploads aren&apos;t set up on this server yet.</div>}
      {error && <div className="alert alert-error">{error}</div>}

      {groups.map((g) => (
        <div key={g.stage || "other"} className="ad-group">
          <h3>{g.stage ? `For ${stageLabel(g.stage)}` : "Other documents"}</h3>
          <ul className="ad-list">
            {g.items.map((it) => (
              <li key={it.typeId} className={`ad-item ad-${it.status}`}>
                <div className="ad-row">
                  <div className="ad-name">
                    <strong>{it.name}</strong>
                    {it.stage && !it.required && <em className="muted"> optional</em>}
                    {it.note && <span className="sub">{it.note}</span>}
                  </div>
                  <span className={`badge ad-s-${it.status}`}>{docStatusLabels[it.status]}</span>
                </div>
                {(it.status === "rejected" || it.status === "not_needed") && it.reason && <p className="ad-reason">“{it.reason}”</p>}
                {it.reviewedBy && it.reviewedAt && (
                  <span className="sub">
                    {docStatusLabels[it.status]} by {it.reviewedBy}, {formatDateTime(it.reviewedAt)}
                  </span>
                )}
                {it.files.length > 0 && (
                  <ul className="ad-files">
                    {it.files.map((f) => (
                      <li key={f.id}>
                        <Icon name="file" size={14} />
                        {view ? (
                          <a href={`/api/admin/documents/${f.id}`} download>
                            {f.fileName}
                          </a>
                        ) : (
                          <span>{f.fileName}</span>
                        )}
                        <small className="muted">
                          {formatBytes(f.sizeBytes)} · {f.uploadedBy ? `by ${f.uploadedBy}` : "by the student"} · {formatDateTime(f.createdAt)}
                        </small>
                        {manage && (
                          <button className="link-btn ad-x" onClick={() => remove(f.id)} aria-label={`Remove ${f.fileName}`}>
                            Remove
                          </button>
                        )}
                      </li>
                    ))}
                  </ul>
                )}
                {manage && (
                  <div className="ad-actions">
                    {it.files.length > 0 && it.status !== "approved" && (
                      <button className="btn btn-sm btn-primary" onClick={() => setStatus(it, "approved")}>
                        Approve
                      </button>
                    )}
                    {it.files.length > 0 && it.status !== "rejected" && (
                      <button className="btn btn-sm btn-light" onClick={() => setAsking({ doc: it, status: "rejected" })}>
                        Ask for a new copy
                      </button>
                    )}
                    {it.status !== "not_needed" && it.status !== "approved" && it.required && (
                      <button className="btn btn-sm btn-light" onClick={() => setAsking({ doc: it, status: "not_needed" })}>
                        Not needed
                      </button>
                    )}
                    {(it.status === "approved" || it.status === "not_needed" || it.status === "rejected") && (
                      <button className="link-btn" onClick={() => setStatus(it, it.files.length ? "uploaded" : "missing")}>
                        Undo
                      </button>
                    )}
                    {data.uploadsReady && it.files.length < it.maxFiles && <UploadButton onFiles={(f) => upload(it.typeId, f)} />}
                  </div>
                )}
              </li>
            ))}
          </ul>
        </div>
      ))}

      {manage && data.uploadsReady && types.length > 0 && (
        <div className="ad-extra">
          <select aria-label="Another document" value={extraType} onChange={(e) => setExtraType(e.target.value)}>
            <option value="">Upload another document…</option>
            {types.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
              </option>
            ))}
          </select>
          {extraType && <UploadButton onFiles={(f) => upload(Number(extraType), f).then(() => setExtraType(""))} />}
        </div>
      )}

      {asking && <ReasonDialog asking={asking} onCancel={() => setAsking(null)} onSave={(reason) => setStatus(asking.doc, asking.status, reason)} />}
    </section>
  );
}

function UploadButton({ onFiles }: { onFiles: (f: FileList | null) => Promise<void> | void }) {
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
      <button type="button" className="btn btn-sm btn-light" disabled={busy} onClick={() => ref.current?.click()}>
        <Icon name="up" size={14} /> {busy ? "Uploading…" : "Upload"}
      </button>
    </>
  );
}

function ReasonDialog({ asking, onCancel, onSave }: { asking: { doc: AppDocument; status: DocStatus }; onCancel: () => void; onSave: (r: string) => Promise<void> }) {
  const [reason, setReason] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const reject = asking.status === "rejected";
  return (
    <div className="modal-backdrop" onClick={onCancel}>
      <form
        className="modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="ad-dialog"
        onClick={(e) => e.stopPropagation()}
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          setErr("");
          try {
            await onSave(reason.trim());
          } catch (x) {
            setErr(x instanceof AdminApiError ? (x.fields.reason ?? x.message) : "Couldn't save.");
          } finally {
            setBusy(false);
          }
        }}
      >
        <h2 id="ad-dialog">
          {reject ? "Ask for a new copy" : "Not needed"}: {asking.doc.name}
        </h2>
        <div className="field">
          <label htmlFor="ad-reason">{reject ? "What should the student fix? They will see this." : "Why doesn't this student need it?"}</label>
          <textarea id="ad-reason" rows={3} value={reason} onChange={(e) => setReason(e.target.value)} autoFocus />
          {err && <span className="field-error">{err}</span>}
        </div>
        <div className="modal-actions">
          <button type="button" className="btn btn-light" onClick={onCancel}>
            Cancel
          </button>
          <button className="btn btn-primary" disabled={busy}>
            {busy ? "Saving…" : "Save"}
          </button>
        </div>
      </form>
    </div>
  );
}
