"use client";

import { useCallback, useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import Icon from "@/components/Icon";
import { AdminApiError, adminApi, formatDateTime, type PushOverview } from "@/lib/admin";

const TITLE_MAX = 65;
const BODY_MAX = 240;

export default function NotificationsPage() {
  const [data, setData] = useState<PushOverview | null>(null);
  const [error, setError] = useState("");
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [link, setLink] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [confirming, setConfirming] = useState(false);
  const [sending, setSending] = useState(false);
  const [notice, setNotice] = useState("");

  const load = useCallback(() => {
    adminApi<PushOverview>("/push")
      .then(setData)
      .catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  // Refresh while a notification is still being delivered.
  const inFlight = data?.items.some((n) => n.status === "sending");
  useEffect(() => {
    if (!inFlight) return;
    const t = setInterval(load, 2000);
    return () => clearInterval(t);
  }, [inFlight, load]);

  function review(e: React.FormEvent) {
    e.preventDefault();
    const errs: Record<string, string> = {};
    if (!title.trim()) errs.title = "Enter a title.";
    if (!body.trim()) errs.body = "Enter a message.";
    setErrors(errs);
    setNotice("");
    if (Object.keys(errs).length === 0) setConfirming(true);
  }

  async function send() {
    setSending(true);
    try {
      await adminApi("/push/send", { method: "POST", body: { title, body, link } });
      setTitle("");
      setBody("");
      setLink("");
      setNotice("Sending now. Results appear below in a few seconds.");
      setConfirming(false);
      load();
    } catch (err) {
      setConfirming(false);
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setErrors(err.fields);
      else setError(err instanceof Error ? err.message : "Couldn't send.");
    } finally {
      setSending(false);
    }
  }

  if (!data) return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;

  const count = (v: string, max: number) => (
    <span className={`char-count${v.length > max ? " over" : ""}`}>
      {v.length}/{max}
    </span>
  );

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Notifications</h1>
          <p>Send a message that pops up on the phones and computers of visitors who turned on notifications.</p>
        </div>
      </div>

      <div className="tiles" style={{ gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))" }}>
        <div className="tile">
          <div className="tile-label">People subscribed</div>
          <div className="tile-value">{data.subscribers.toLocaleString()}</div>
          <div className="tile-note">devices that will receive the next message</div>
        </div>
        <div className="tile">
          <div className="tile-label">Messages sent</div>
          <div className="tile-value">{data.items.length.toLocaleString()}</div>
          <div className="tile-note">{data.items[0] ? `last ${formatDateTime(data.items[0].createdAt)}` : "none yet"}</div>
        </div>
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {!data.configured && (
        <div className="alert alert-warn">
          Sending isn&apos;t set up on the server yet: it needs the Firebase service account key. Visitors can already subscribe.
        </div>
      )}

      <div className="editor-grid">
        <form className="panel" onSubmit={review} noValidate>
          <h2>New notification</h2>
          {notice && <div className="alert alert-ok">{notice}</div>}
          <div className="field">
            <label htmlFor="n-title">
              Title <span className="req">*</span> {count(title, TITLE_MAX)}
            </label>
            <input id="n-title" value={title} maxLength={TITLE_MAX} onChange={(e) => setTitle(e.target.value)} placeholder="Australia July intake is open" aria-invalid={!!errors.title} />
            {errors.title && <p className="field-error">{errors.title}</p>}
          </div>
          <div className="field">
            <label htmlFor="n-body">
              Message <span className="req">*</span> {count(body, BODY_MAX)}
            </label>
            <textarea id="n-body" className="short" rows={3} value={body} maxLength={BODY_MAX} onChange={(e) => setBody(e.target.value)} placeholder="Applications close on 15 March. Book a free counselling session today." aria-invalid={!!errors.body} />
            {errors.body && <p className="field-error">{errors.body}</p>}
          </div>
          <div className="field">
            <label htmlFor="n-link">Opens this page when tapped</label>
            <input id="n-link" value={link} onChange={(e) => setLink(e.target.value)} placeholder="/visa" aria-invalid={!!errors.link} />
            {errors.link ? <p className="field-error">{errors.link}</p> : <p className="hint">A page on this site like /visa or /p/scholarship, or a full https:// link. Leave empty for the homepage.</p>}
          </div>
          <button className="btn btn-primary" disabled={!data.configured || data.subscribers === 0}>
            <Icon name="send" size={16} /> Review and send
          </button>
          {data.configured && data.subscribers === 0 && <p className="hint">Nobody has turned on notifications yet.</p>}
        </form>

        <section>
          <h2 style={{ fontSize: "0.85rem", textTransform: "uppercase", letterSpacing: "0.06em", color: "var(--a-ink-3)" }}>Preview</h2>
          <div className="notif-preview" aria-label="Notification preview">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src="/notification-icon.png" alt="" width={40} height={40} />
            <div>
              <span className="notif-site">kansas.edu.np</span>
              <strong>{title || "Notification title"}</strong>
              <p>{body || "Your message appears here."}</p>
            </div>
          </div>
          <p className="hint" style={{ marginTop: "0.6rem" }}>
            Exactly how it looks depends on the visitor&apos;s phone or browser. Long text may be cut off.
          </p>
        </section>
      </div>

      <section className="panel">
        <h2>Sent</h2>
        <div className="table-wrap" style={{ border: 0 }}>
          <table>
            <thead>
              <tr>
                <th>Notification</th>
                <th>Sent</th>
                <th>Result</th>
              </tr>
            </thead>
            <tbody>
              {data.items.length === 0 ? (
                <tr>
                  <td colSpan={3} className="empty">
                    Nothing sent yet.
                  </td>
                </tr>
              ) : (
                data.items.map((n) => (
                  <tr key={n.id}>
                    <td>
                      <strong>{n.title}</strong>
                      <span className="sub">{n.body}</span>
                      {n.link && <span className="sub">→ {n.link}</span>}
                    </td>
                    <td className="muted">
                      {formatDateTime(n.createdAt)}
                      {n.sentBy && <span className="sub">by {n.sentBy}</span>}
                    </td>
                    <td>
                      {n.status === "sending" ? (
                        <span className="badge badge-in_progress">Sending to {n.recipients}…</span>
                      ) : (
                        <>
                          <span className={`badge ${n.status === "sent" ? "badge-converted" : "badge-closed"}`}>
                            {n.status === "sent" ? `Delivered to ${n.delivered}` : "Failed"}
                          </span>
                          {n.failed > 0 && <span className="sub">{n.failed} not delivered (device unsubscribed or offline)</span>}
                        </>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>

      {confirming && (
        <ConfirmDialog
          title={`Send to ${data.subscribers.toLocaleString()} ${data.subscribers === 1 ? "device" : "devices"}?`}
          message={`“${title.trim()}” will pop up for everyone who turned on notifications. This can't be undone.`}
          confirmLabel="Send now"
          busyLabel="Sending…"
          tone="primary"
          busy={sending}
          onConfirm={send}
          onCancel={() => setConfirming(false)}
        />
      )}
    </>
  );
}
