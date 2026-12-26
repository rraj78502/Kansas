"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { AdminApiError, adminApi, formatDateTime, messageStatusLabels, type Channel, type MessageTemplate, type Placeholder, type SentMessage } from "@/lib/admin";

type Templates = { templates: MessageTemplate[]; placeholders: Placeholder[]; email: boolean; sms: boolean };
type Preview = { message: { to: string; subject: string; body: string; segments: number; unicode: boolean; units: number; ready: boolean }; problems: Record<string, string> };

/** One sent (or waiting) message, used on the enquiry and in the log. */
export function MessageRow({ m, showName, onChange }: { m: SentMessage; showName?: boolean; onChange: () => void }) {
  const [open, setOpen] = useState(false);
  const [err, setErr] = useState("");
  async function act(action: "cancel" | "retry") {
    setErr("");
    try {
      await adminApi(`/messages/${m.id}/${action}`, { method: "POST", body: {} });
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Couldn't do that.");
    }
    onChange();
  }
  return (
    <li className={`mg-row mg-${m.status}`}>
      <span className={`mg-ch mg-ch-${m.channel}`}>{m.channel === "sms" ? "SMS" : "Email"}</span>
      <div className="mg-main">
        <button className="mg-head" onClick={() => setOpen(!open)} aria-expanded={open}>
          {showName && m.enquiryName && <strong>{m.enquiryName} · </strong>}
          {m.channel === "email" ? m.subject : m.body.slice(0, 90) + (m.body.length > 90 ? "…" : "")}
        </button>
        <div className="mg-meta">
          <span className={`mg-status mg-status-${m.status}`}>{messageStatusLabels[m.status]}</span>
          <span>to {m.to}</span>
          <span>{formatDateTime(m.sentAt ?? m.createdAt)}</span>
          {m.sentByName && <span>by {m.sentByName}</span>}
          {m.templateName && <span>template “{m.templateName}”</span>}
          {m.channel === "sms" && m.segments > 1 && <span>{m.segments} parts</span>}
          {showName && m.enquiryId && <Link href={`/admin/enquiries/${m.enquiryId}#messages`}>Open record</Link>}
        </div>
        {m.status === "failed" && m.error && <div className="mg-error">{m.error}</div>}
        {err && <div className="mg-error">{err}</div>}
        {open && <pre className="mg-body">{m.body}</pre>}
      </div>
      <div className="mg-actions">
        {m.status === "queued" && (
          <button className="link-btn" onClick={() => act("cancel")}>
            Cancel
          </button>
        )}
        {m.status === "failed" && (
          <button className="btn btn-sm btn-light" onClick={() => act("retry")}>
            Try again
          </button>
        )}
      </div>
    </li>
  );
}

/** Email / SMS panel on an enquiry: history for the person, and the composer. */
export function MessagesPanel({ enquiryId, email, phone }: { enquiryId: number; email: string; phone: string }) {
  const [items, setItems] = useState<SentMessage[] | null>(null);
  const [composing, setComposing] = useState<Channel | null>(null);
  const [notice, setNotice] = useState("");
  const load = useCallback(
    () =>
      adminApi<{ items: SentMessage[] }>(`/messages?enquiry=${enquiryId}&pageSize=50`)
        .then((d) => setItems(d.items))
        .catch(() => setItems([])),
    [enquiryId],
  );
  useEffect(() => {
    void load();
  }, [load]);
  return (
    <section className="panel" id="messages">
      <div className="mg-panel-head">
        <h2>Email and SMS{items && items.length > 0 ? ` (${items.length})` : ""}</h2>
        <div className="vp-actions">
          <button className="btn btn-sm btn-light" onClick={() => setComposing("email")} disabled={!email}>
            Write email
          </button>
          <button className="btn btn-sm btn-light" onClick={() => setComposing("sms")} disabled={!phone}>
            Write SMS
          </button>
        </div>
      </div>
      {notice && <div className="alert alert-ok">{notice}</div>}
      {items === null ? (
        <p className="muted">Loading…</p>
      ) : items.length === 0 ? (
        <p className="muted">No messages yet. Replies come to your own inbox (email) or phone.</p>
      ) : (
        <ul className="mg-list">
          {items.map((m) => (
            <MessageRow key={m.id} m={m} onChange={load} />
          ))}
        </ul>
      )}
      {composing && (
        <Composer
          enquiryId={enquiryId}
          channel={composing}
          onClose={() => setComposing(null)}
          onSent={(m) => {
            setComposing(null);
            setNotice(m.status === "sent" ? `${m.channel === "sms" ? "SMS" : "Email"} sent to ${m.to}.` : m.status === "queued" ? `Saved. It will be sent to ${m.to} once ${m.channel === "sms" ? "SMS" : "email"} is set up.` : `Not sent: ${m.error || "see below"}.`);
            void load();
          }}
        />
      )}
    </section>
  );
}

function Composer({ enquiryId, channel, onClose, onSent }: { enquiryId: number; channel: Channel; onClose: () => void; onSent: (m: SentMessage) => void }) {
  const [tpl, setTpl] = useState<Templates | null>(null);
  const [templateId, setTemplateId] = useState(0);
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [preview, setPreview] = useState<Preview | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const bodyRef = useRef<HTMLTextAreaElement>(null);
  const label = channel === "sms" ? "SMS" : "email";

  useEffect(() => {
    adminApi<Templates>("/message-templates").then(setTpl).catch(() => {});
  }, []);
  // Live preview with the student's details filled in (debounced).
  useEffect(() => {
    if (!body.trim() && !subject.trim()) {
      setPreview(null);
      return;
    }
    const t = setTimeout(() => {
      adminApi<Preview>("/messages/preview", { method: "POST", body: { enquiryId, channel, subject, body } })
        .then(setPreview)
        .catch(() => {});
    }, 350);
    return () => clearTimeout(t);
  }, [enquiryId, channel, subject, body]);

  function pick(id: number) {
    setTemplateId(id);
    const t = tpl?.templates.find((x) => x.id === id);
    if (t) {
      setSubject(t.subject);
      setBody(t.body);
    }
  }
  function insert(key: string) {
    const el = bodyRef.current;
    const tag = `{{${key}}}`;
    if (!el) return setBody(body + tag);
    const at = el.selectionStart ?? body.length;
    setBody(body.slice(0, at) + tag + body.slice(el.selectionEnd ?? at));
    requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(at + tag.length, at + tag.length);
    });
  }
  async function send(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setFields({});
    try {
      onSent(await adminApi<SentMessage>(`/enquiries/${enquiryId}/messages`, { method: "POST", body: { channel, templateId, subject, body } }));
    } catch (err) {
      setFields(err instanceof AdminApiError && Object.keys(err.fields).length ? err.fields : { form: err instanceof Error ? err.message : "Couldn't send." });
    } finally {
      setBusy(false);
    }
  }

  const ready = channel === "sms" ? tpl?.sms : tpl?.email;
  const p = preview?.message;
  const problems = { ...(preview?.problems ?? {}), ...fields };
  const templates = tpl?.templates.filter((t) => t.channel === channel) ?? [];
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <form className="modal modal-wide" role="dialog" aria-modal="true" aria-labelledby="mg-h" onClick={(e) => e.stopPropagation()} onSubmit={send}>
        <h2 id="mg-h">{channel === "sms" ? "Write an SMS" : "Write an email"}</h2>
        {tpl && !ready && (
          <div className="alert alert-warn">
            {channel === "sms" ? "SMS" : "Email"} isn&apos;t set up on the server yet. You can still write this: it is saved and sent automatically once it is set up (if that is within 7 days).
          </div>
        )}
        {problems.to && <div className="alert alert-error">{problems.to}</div>}
        <div className="mg-compose">
          <div>
            <div className="field">
              <label htmlFor="mg-tpl">Start from a template</label>
              <select id="mg-tpl" value={templateId} onChange={(e) => pick(Number(e.target.value))}>
                <option value={0}>Blank {label}</option>
                {templates.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name}
                  </option>
                ))}
              </select>
            </div>
            {channel === "email" && (
              <div className="field">
                <label htmlFor="mg-subject">Subject</label>
                <input id="mg-subject" value={subject} maxLength={200} onChange={(e) => setSubject(e.target.value)} />
                {problems.subject && <span className="field-error">{problems.subject}</span>}
              </div>
            )}
            <div className="field">
              <label htmlFor="mg-body">Message</label>
              <textarea id="mg-body" ref={bodyRef} rows={channel === "sms" ? 5 : 11} value={body} onChange={(e) => setBody(e.target.value)} />
              {problems.body && <span className="field-error">{problems.body}</span>}
            </div>
            {tpl && (
              <div className="mg-chips" aria-label="Insert a placeholder">
                {tpl.placeholders.map((ph) => (
                  <button type="button" key={ph.Key} className="mg-chip" title={`Insert {{${ph.Key}}}`} onClick={() => insert(ph.Key)}>
                    {ph.Label}
                  </button>
                ))}
              </div>
            )}
          </div>
          <div className="mg-preview" aria-live="polite">
            <div className="mg-preview-label">What they will receive</div>
            {p ? (
              <>
                <div className="mg-preview-to">To: {p.to || "—"}</div>
                {channel === "email" && <div className="mg-preview-subject">{p.subject || <span className="muted">(no subject)</span>}</div>}
                <pre className="mg-body">{p.body}</pre>
                {channel === "sms" && (
                  <div className={`mg-count${p.segments > 1 ? " mg-count-warn" : ""}`}>
                    {p.units} characters · {p.segments} SMS {p.segments === 1 ? "part" : "parts"}
                    {p.unicode && " · Nepali letters or special characters: 70 per part instead of 160"}
                  </div>
                )}
              </>
            ) : (
              <p className="muted">Pick a template or start typing.</p>
            )}
          </div>
        </div>
        {problems.form && <div className="alert alert-error">{problems.form}</div>}
        {channel === "email" && <p className="muted">Replies go to your own email address.</p>}
        <div className="vp-actions">
          <button className="btn btn-primary" disabled={busy || !body.trim()}>
            {busy ? "Sending…" : ready === false ? `Save ${label}` : `Send ${label}`}
          </button>
          <button type="button" className="btn btn-light" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </div>
  );
}
