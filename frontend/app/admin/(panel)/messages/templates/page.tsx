"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, can, type Channel, type MessageTemplate, type Placeholder } from "@/lib/admin";

type Resp = { templates: MessageTemplate[]; placeholders: Placeholder[] };
type Draft = { id: number; name: string; channel: Channel; subject: string; body: string; archived: boolean };

export default function TemplatesPage() {
  const { user } = useAdmin();
  const edit = can(user, "messages.templates");
  const [archived, setArchived] = useState(false);
  const [data, setData] = useState<Resp | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [msg, setMsg] = useState("");
  const load = useCallback(() => adminApi<Resp>(`/message-templates${archived ? "?archived=1" : ""}`).then(setData), [archived]);
  useEffect(() => {
    void load();
  }, [load]);

  async function toggleArchive(t: MessageTemplate) {
    await adminApi(`/message-templates/${t.id}`, { method: "PUT", body: { name: t.name, channel: t.channel, subject: t.subject, body: t.body, archived: !t.archived } });
    setMsg(t.archived ? `“${t.name}” is back in use.` : `“${t.name}” archived.`);
    void load();
  }

  const group = (ch: Channel) => data?.templates.filter((t) => t.channel === ch) ?? [];
  return (
    <>
      <Link href="/admin/messages" className="back-link">
        ← Messages
      </Link>
      <div className="admin-head">
        <div>
          <h1>Message templates</h1>
          <p>Shared starting points for emails and SMS. Placeholders such as the student&apos;s first name are filled in when you send.</p>
        </div>
        {edit && (
          <button className="btn btn-primary" onClick={() => setDraft({ id: 0, name: "", channel: "email", subject: "", body: "", archived: false })}>
            New template
          </button>
        )}
      </div>
      {msg && <div className="alert alert-ok">{msg}</div>}
      <div className="toolbar">
        <label className="check-row">
          <input type="checkbox" checked={archived} onChange={(e) => setArchived(e.target.checked)} /> Show archived
        </label>
      </div>
      {(["email", "sms"] as Channel[]).map((ch) => (
        <section className="panel" key={ch}>
          <h2>{ch === "email" ? "Email" : "SMS"}</h2>
          {group(ch).length === 0 ? (
            <p className="muted">None.</p>
          ) : (
            <ul className="mg-list">
              {group(ch).map((t) => (
                <li key={t.id} className="mg-row">
                  <div className="mg-main">
                    <strong>{t.name}</strong>
                    {t.subject && <div className="muted">{t.subject}</div>}
                    <pre className="mg-body mg-body-short">{t.body}</pre>
                  </div>
                  {edit && (
                    <div className="mg-actions">
                      {!t.archived && (
                        <button className="btn btn-sm btn-light" onClick={() => setDraft({ ...t })}>
                          Edit
                        </button>
                      )}
                      <button className="link-btn" onClick={() => toggleArchive(t)}>
                        {t.archived ? "Restore" : "Archive"}
                      </button>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>
      ))}
      {draft && data && (
        <Editor
          draft={draft}
          placeholders={data.placeholders}
          onClose={() => setDraft(null)}
          onSaved={(t) => {
            setDraft(null);
            setMsg(`“${t.name}” saved.`);
            void load();
          }}
        />
      )}
    </>
  );
}

function Editor({ draft, placeholders, onClose, onSaved }: { draft: Draft; placeholders: Placeholder[]; onClose: () => void; onSaved: (t: MessageTemplate) => void }) {
  const [d, setD] = useState(draft);
  const [fields, setFields] = useState<Record<string, string>>({});
  const ref = useRef<HTMLTextAreaElement>(null);
  function insert(key: string) {
    const el = ref.current;
    const tag = `{{${key}}}`;
    const at = el?.selectionStart ?? d.body.length;
    setD({ ...d, body: d.body.slice(0, at) + tag + d.body.slice(el?.selectionEnd ?? at) });
  }
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <form
        className="modal modal-wide"
        role="dialog"
        aria-modal="true"
        aria-labelledby="te-h"
        onClick={(e) => e.stopPropagation()}
        onSubmit={async (e) => {
          e.preventDefault();
          setFields({});
          try {
            const { id, ...body } = d;
            onSaved(await adminApi<MessageTemplate>(id ? `/message-templates/${id}` : "/message-templates", { method: id ? "PUT" : "POST", body }));
          } catch (err) {
            if (err instanceof AdminApiError) setFields(Object.keys(err.fields).length ? err.fields : { form: err.message });
          }
        }}
      >
        <h2 id="te-h">{d.id ? "Edit template" : "New template"}</h2>
        <div className="form-row">
          <div className="field">
            <label htmlFor="te-name">Name</label>
            <input id="te-name" value={d.name} maxLength={80} onChange={(e) => setD({ ...d, name: e.target.value })} autoFocus />
            {fields.name && <span className="field-error">{fields.name}</span>}
          </div>
          <div className="field">
            <label htmlFor="te-ch">Type</label>
            <select id="te-ch" value={d.channel} onChange={(e) => setD({ ...d, channel: e.target.value as Channel })}>
              <option value="email">Email</option>
              <option value="sms">SMS</option>
            </select>
          </div>
        </div>
        {d.channel === "email" && (
          <div className="field">
            <label htmlFor="te-subject">Subject</label>
            <input id="te-subject" value={d.subject} maxLength={200} onChange={(e) => setD({ ...d, subject: e.target.value })} />
            {fields.subject && <span className="field-error">{fields.subject}</span>}
          </div>
        )}
        <div className="field">
          <label htmlFor="te-body">Message</label>
          <textarea id="te-body" ref={ref} rows={d.channel === "sms" ? 5 : 11} value={d.body} onChange={(e) => setD({ ...d, body: e.target.value })} />
          {fields.body && <span className="field-error">{fields.body}</span>}
        </div>
        <div className="mg-chips" aria-label="Insert a placeholder">
          {placeholders.map((ph) => (
            <button type="button" key={ph.Key} className="mg-chip" onClick={() => insert(ph.Key)}>
              {ph.Label}
            </button>
          ))}
        </div>
        {fields.form && <div className="alert alert-error">{fields.form}</div>}
        <div className="vp-actions">
          <button className="btn btn-primary">Save template</button>
          <button type="button" className="btn btn-light" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </div>
  );
}
