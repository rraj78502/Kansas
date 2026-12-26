"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import Pager from "@/components/admin/Pager";
import {
  AdminApiError,
  adminApi,
  campaignStatusLabels,
  formatDateTime,
  sources as sourceList,
  statuses as statusList,
  type Campaign,
  type CampaignRecipient,
  type Channel,
  type MessageTemplate,
  type Placeholder,
} from "@/lib/admin";

type Options = { services: { id: number; name: string }[]; placeholders: Placeholder[]; email: boolean; sms: boolean; max: number };
type Stats = { count: number; matched: number; noAddress: number; optedOut: number; duplicates: number; tooMany: boolean };
type Audience = {
  stats: Stats;
  sample: { name: string; address: string }[];
  preview: { to: string; subject: string; body: string; segments: number; unicode: boolean; units: number; ready: boolean };
};

export default function CampaignPage() {
  const { id } = useParams<{ id: string }>();
  const [c, setC] = useState<Campaign | null>(null);
  const [ready, setReady] = useState(true);
  const [error, setError] = useState("");
  const load = useCallback(
    () =>
      adminApi<{ campaign: Campaign; ready: boolean }>(`/campaigns/${id}`)
        .then((d) => {
          setC(d.campaign);
          setReady(d.ready);
        })
        .catch((e) => setError(e.message)),
    [id],
  );
  useEffect(() => {
    void load();
  }, [load]);
  if (!c) return error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>;
  return c.status === "draft" ? <Editor initial={c} onStarted={load} /> : <Progress c={c} ready={ready} reload={load} />;
}

function Editor({ initial, onStarted }: { initial: Campaign; onStarted: () => void }) {
  const router = useRouter();
  const [c, setC] = useState(initial);
  const [opts, setOpts] = useState<Options | null>(null);
  const [templates, setTemplates] = useState<MessageTemplate[]>([]);
  const [aud, setAud] = useState<Audience | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<{ kind: "ok" | "warn" | "error"; text: string } | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [dirty, setDirty] = useState(false);
  const bodyRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    adminApi<Options>("/campaigns/options").then(setOpts).catch(() => {});
    adminApi<{ templates: MessageTemplate[] }>("/message-templates")
      .then((d) => setTemplates(d.templates))
      .catch(() => {});
  }, []);
  // Live audience count and preview.
  useEffect(() => {
    const t = setTimeout(() => {
      adminApi<Audience>("/campaigns/audience", { method: "POST", body: { name: "", channel: c.channel, audience: c.audience, subject: c.subject, body: c.body } })
        .then(setAud)
        .catch(() => setAud(null));
    }, 400);
    return () => clearTimeout(t);
  }, [c.channel, c.audience, c.subject, c.body]);

  const set = (patch: Partial<Campaign>) => {
    setC({ ...c, ...patch });
    setDirty(true);
  };
  const setAudience = (patch: Partial<Campaign["audience"]>) => set({ audience: { ...c.audience, ...patch } });
  const toggle = (list: string[], v: string) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);

  async function save(quiet = false) {
    setFields({});
    try {
      const out = await adminApi<Campaign>(`/campaigns/${c.id}`, {
        method: "PUT",
        body: { name: c.name, channel: c.channel, audience: { ...c.audience, statuses: c.audience.statuses ?? [], sources: c.audience.sources ?? [] }, subject: c.subject, body: c.body },
      });
      setC(out);
      setDirty(false);
      if (!quiet) setMsg({ kind: "ok", text: "Draft saved." });
      return true;
    } catch (e) {
      if (e instanceof AdminApiError && Object.keys(e.fields).length) setFields(e.fields);
      else setMsg({ kind: "error", text: e instanceof Error ? e.message : "Couldn't save." });
      return false;
    }
  }
  async function test() {
    if (!(await save(true))) return;
    try {
      const r = await adminApi<{ sentTo: string }>(`/campaigns/${c.id}/test`, { method: "POST", body: {} });
      setMsg({ kind: "ok", text: `Test sent to ${r.sentTo}.` });
    } catch (e) {
      if (e instanceof AdminApiError && Object.keys(e.fields).length) setFields(e.fields);
      else setMsg({ kind: "warn", text: e instanceof Error ? e.message : "Couldn't send a test." });
    }
  }
  async function send() {
    if (!aud) return;
    try {
      await adminApi(`/campaigns/${c.id}/send`, { method: "POST", body: { count: aud.stats.count } });
      setConfirming(false);
      onStarted();
    } catch (e) {
      setConfirming(false);
      if (e instanceof AdminApiError && Object.keys(e.fields).length) setFields(e.fields);
      else setMsg({ kind: "warn", text: e instanceof Error ? e.message : "Couldn't send." });
    }
  }
  async function remove() {
    if (!window.confirm("Delete this draft?")) return;
    await adminApi(`/campaigns/${c.id}`, { method: "DELETE" });
    router.push("/admin/campaigns");
  }
  function pick(tid: number) {
    const t = templates.find((x) => x.id === tid);
    if (t) set({ subject: t.subject, body: t.body });
  }
  function insert(key: string) {
    const el = bodyRef.current;
    const tag = `{{${key}}}`;
    const at = el?.selectionStart ?? c.body.length;
    set({ body: c.body.slice(0, at) + tag + c.body.slice(el?.selectionEnd ?? at) });
  }

  const a = c.audience;
  const st = aud?.stats;
  const ready = c.channel === "sms" ? opts?.sms : opts?.email;
  const p = aud?.preview;
  return (
    <>
      <Link href="/admin/campaigns" className="back-link">
        ← Campaigns
      </Link>
      <div className="admin-head">
        <div>
          <h1>{c.name || "Campaign"}</h1>
          <p>Draft · last saved {formatDateTime(c.updatedAt)}</p>
        </div>
        <div className="vp-actions">
          <button className="link-btn vp-del" onClick={remove}>
            Delete draft
          </button>
          <button className="btn btn-light" onClick={() => save()}>
            {dirty ? "Save draft" : "Saved"}
          </button>
        </div>
      </div>
      {msg && <div className={`alert alert-${msg.kind}`}>{msg.text}</div>}

      <section className="panel">
        <h2>1. Name and type</h2>
        <div className="form-row">
          <div className="field">
            <label htmlFor="cp-name">Campaign name (only staff see it)</label>
            <input id="cp-name" value={c.name} maxLength={120} onChange={(e) => set({ name: e.target.value })} />
            {fields.name && <span className="field-error">{fields.name}</span>}
          </div>
          <div className="field">
            <span className="field-label">Send as</span>
            <div className="seg" role="radiogroup" aria-label="Send as">
              {(["email", "sms"] as Channel[]).map((ch) => (
                <button key={ch} type="button" role="radio" aria-checked={c.channel === ch} className={c.channel === ch ? "on" : ""} onClick={() => set({ channel: ch, audience: ch === "sms" && a.kind === "subscribers" ? { ...a, kind: "enquiries" } : a })}>
                  {ch === "sms" ? "SMS" : "Email"}
                </button>
              ))}
            </div>
          </div>
        </div>
      </section>

      <section className="panel">
        <h2>2. Who gets it</h2>
        <div className="seg" role="radiogroup" aria-label="Audience">
          <button type="button" role="radio" aria-checked={a.kind === "enquiries"} className={a.kind === "enquiries" ? "on" : ""} onClick={() => setAudience({ kind: "enquiries" })}>
            Students who enquired
          </button>
          <button type="button" role="radio" aria-checked={a.kind === "subscribers"} className={a.kind === "subscribers" ? "on" : ""} disabled={c.channel === "sms"} onClick={() => setAudience({ kind: "subscribers" })}>
            Newsletter subscribers
          </button>
        </div>
        {a.kind === "enquiries" && (
          <div className="cp-filters">
            <fieldset>
              <legend>Enquiry status (none ticked = any)</legend>
              {statusList.map((s) => (
                <label key={s.value} className="check-row">
                  <input type="checkbox" checked={(a.statuses ?? []).includes(s.value)} onChange={() => setAudience({ statuses: toggle(a.statuses ?? [], s.value) })} /> {s.label}
                </label>
              ))}
            </fieldset>
            <fieldset>
              <legend>Came from (none ticked = any)</legend>
              {sourceList.map((s) => (
                <label key={s.value} className="check-row">
                  <input type="checkbox" checked={(a.sources ?? []).includes(s.value)} onChange={() => setAudience({ sources: toggle(a.sources ?? [], s.value) })} /> {s.label}
                </label>
              ))}
            </fieldset>
            <div>
              <div className="field">
                <label htmlFor="cp-country">Country they asked about</label>
                <input id="cp-country" value={a.country ?? ""} placeholder="Any, or e.g. Australia" onChange={(e) => setAudience({ country: e.target.value })} />
              </div>
              <div className="field">
                <label htmlFor="cp-service">Interested in</label>
                <select id="cp-service" value={a.serviceId ?? 0} onChange={(e) => setAudience({ serviceId: Number(e.target.value) })}>
                  <option value={0}>Any service</option>
                  {opts?.services.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
                </select>
              </div>
              <div className="form-row">
                <div className="field">
                  <label htmlFor="cp-from">Enquired from</label>
                  <input id="cp-from" type="date" value={a.from ?? ""} onChange={(e) => setAudience({ from: e.target.value })} />
                </div>
                <div className="field">
                  <label htmlFor="cp-to">to</label>
                  <input id="cp-to" type="date" value={a.to ?? ""} onChange={(e) => setAudience({ to: e.target.value })} />
                </div>
              </div>
            </div>
          </div>
        )}
        {fields.audience && <div className="alert alert-error">{fields.audience}</div>}
        {st && (
          <div className="cp-count" aria-live="polite">
            <strong>{st.count}</strong> {st.count === 1 ? "person" : "people"} will get it
            <span className="muted">
              {" "}
              · {st.matched} matched
              {st.duplicates > 0 && ` · ${st.duplicates} share an address`}
              {st.noAddress > 0 && ` · ${st.noAddress} without ${c.channel === "sms" ? "a Nepali mobile" : "an email address"}`}
              {st.optedOut > 0 && ` · ${st.optedOut} on the do-not-contact list`}
            </span>
            {st.tooMany && <div className="field-error">That is more than {opts?.max ?? 5000}. Narrow the filters.</div>}
            {aud && aud.sample.length > 0 && <div className="cp-sample">For example: {aud.sample.map((x) => x.name || x.address).join(", ")}</div>}
          </div>
        )}
      </section>

      <section className="panel">
        <h2>3. Message</h2>
        <div className="mg-compose">
          <div>
            {templates.filter((t) => t.channel === c.channel).length > 0 && (
              <div className="field">
                <label htmlFor="cp-tpl">Start from a template</label>
                <select id="cp-tpl" value={0} onChange={(e) => pick(Number(e.target.value))}>
                  <option value={0}>Choose…</option>
                  {templates
                    .filter((t) => t.channel === c.channel)
                    .map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.name}
                      </option>
                    ))}
                </select>
              </div>
            )}
            {c.channel === "email" && (
              <div className="field">
                <label htmlFor="cp-subject">Subject</label>
                <input id="cp-subject" value={c.subject} maxLength={200} onChange={(e) => set({ subject: e.target.value })} />
                {fields.subject && <span className="field-error">{fields.subject}</span>}
              </div>
            )}
            <div className="field">
              <label htmlFor="cp-body">Message</label>
              <textarea id="cp-body" ref={bodyRef} rows={c.channel === "sms" ? 5 : 12} value={c.body} onChange={(e) => set({ body: e.target.value })} />
              {fields.body && <span className="field-error">{fields.body}</span>}
            </div>
            {opts && (
              <div className="mg-chips" aria-label="Insert a placeholder">
                {opts.placeholders.map((ph) => (
                  <button type="button" key={ph.Key} className="mg-chip" onClick={() => insert(ph.Key)}>
                    {ph.Label}
                  </button>
                ))}
              </div>
            )}
            {a.kind === "subscribers" && <p className="muted">Subscribers only gave an email address, so name placeholders come out empty. Write “Hello,” rather than “Dear {"{{first_name}}"}”.</p>}
            <p className="muted">
              {c.channel === "email"
                ? "An unsubscribe link is added at the end of every email. “Your name” is whoever presses Send; replies go to them."
                : "SMS has no unsubscribe link. If someone asks to stop, add their number to the do-not-contact list."}
            </p>
          </div>
          <div className="mg-preview" aria-live="polite">
            <div className="mg-preview-label">Preview{aud?.sample[0] ? ` for ${aud.sample[0].name || aud.sample[0].address}` : ""}</div>
            {p && (c.body || c.subject) ? (
              <>
                {c.channel === "email" && <div className="mg-preview-subject">{p.subject || <span className="muted">(no subject)</span>}</div>}
                <pre className="mg-body">{p.body}</pre>
                {c.channel === "sms" && (
                  <div className={`mg-count${p.segments > 1 ? " mg-count-warn" : ""}`}>
                    {p.units} characters · {p.segments} SMS {p.segments === 1 ? "part" : "parts"} each
                    {st && st.count > 0 && ` · about ${p.segments * st.count} SMS in total`}
                    {p.unicode && " · Nepali letters or special characters: 70 per part"}
                  </div>
                )}
              </>
            ) : (
              <p className="muted">Write the message to see it here.</p>
            )}
          </div>
        </div>
      </section>

      <section className="panel">
        <h2>4. Send</h2>
        {opts && !ready && <div className="alert alert-warn">{c.channel === "sms" ? "SMS" : "Email"} isn&apos;t set up on the server yet. If you send now, the campaign waits and goes out once it is.</div>}
        <p className="muted">It goes out in the background, about {c.channel === "sms" ? "60" : "30"} a minute. You can pause or cancel while it is sending.</p>
        <div className="vp-actions">
          {c.channel === "email" && (
            <button className="btn btn-light" onClick={test} disabled={!c.body.trim()}>
              Send me a test
            </button>
          )}
          <button
            className="btn btn-primary"
            disabled={!st || st.count === 0 || st.tooMany || !c.body.trim() || (c.channel === "email" && !c.subject.trim())}
            onClick={async () => {
              if (await save(true)) setConfirming(true);
            }}
          >
            {st ? `Send to ${st.count} ${st.count === 1 ? "person" : "people"}…` : "Send…"}
          </button>
        </div>
      </section>

      {confirming && st && (
        <div className="modal-backdrop" onClick={() => setConfirming(false)}>
          <div className="modal" role="dialog" aria-modal="true" aria-labelledby="cp-confirm" onClick={(e) => e.stopPropagation()}>
            <h2 id="cp-confirm">
              Send “{c.name}” to {st.count} {st.count === 1 ? "person" : "people"}?
            </h2>
            <p>
              This sends {c.channel === "sms" ? "an SMS" : "an email"} to every one of them. It can be paused or cancelled, but messages already sent can&apos;t be taken back.
            </p>
            <div className="vp-actions">
              <button className="btn btn-primary" onClick={send}>
                Yes, send to {st.count}
              </button>
              <button className="btn btn-light" onClick={() => setConfirming(false)}>
                Not yet
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}

const recipientStatus: Record<string, string> = { queued: "Waiting", sending: "Sending", sent: "Sent", failed: "Failed", skipped: "Skipped", cancelled: "Cancelled" };

function Progress({ c, ready, reload }: { c: Campaign; ready: boolean; reload: () => void }) {
  const [filter, setFilter] = useState("");
  const [pg, setPg] = useState(1);
  const [list, setList] = useState<{ items: CampaignRecipient[]; total: number; page: number; pageSize: number } | null>(null);
  const [error, setError] = useState("");
  const loadList = useCallback(() => {
    adminApi<{ items: CampaignRecipient[]; total: number; page: number; pageSize: number }>(`/campaigns/${c.id}/recipients?page=${pg}&pageSize=50${filter ? `&status=${filter}` : ""}`)
      .then(setList)
      .catch(() => {});
  }, [c.id, pg, filter]);
  useEffect(() => {
    loadList();
  }, [loadList, c.counts.sent]);
  // While it is sending, refresh every 10 seconds.
  useEffect(() => {
    if (c.status !== "sending") return;
    const t = setInterval(reload, 10000);
    return () => clearInterval(t);
  }, [c.status, reload]);

  async function act(action: "pause" | "resume" | "cancel") {
    if (action === "cancel" && !window.confirm(`Cancel? The ${c.counts.queued} people not sent to yet won't get it.`)) return;
    setError("");
    try {
      await adminApi(`/campaigns/${c.id}/${action}`, { method: "POST", body: {} });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't do that.");
    }
    reload();
  }
  const n = c.counts;
  const pct = n.total ? Math.round(((n.total - n.queued) / n.total) * 100) : 0;
  return (
    <>
      <Link href="/admin/campaigns" className="back-link">
        ← Campaigns
      </Link>
      <div className="admin-head">
        <div>
          <h1>{c.name}</h1>
          <p>
            {c.channel === "sms" ? "SMS" : "Email"} · started {c.startedAt && formatDateTime(c.startedAt)}
            {c.sentByName && ` by ${c.sentByName}`}
            {c.finishedAt && ` · finished ${formatDateTime(c.finishedAt)}`}
          </p>
        </div>
        <div className="vp-actions">
          {c.status === "sending" && (
            <button className="btn btn-light" onClick={() => act("pause")}>
              Pause
            </button>
          )}
          {c.status === "paused" && (
            <button className="btn btn-primary" onClick={() => act("resume")}>
              Resume
            </button>
          )}
          {(c.status === "sending" || c.status === "paused") && (
            <button className="link-btn vp-del" onClick={() => act("cancel")}>
              Cancel campaign
            </button>
          )}
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {c.status === "sending" && !ready && <div className="alert alert-warn">{c.channel === "sms" ? "SMS" : "Email"} isn&apos;t set up on the server yet, so this is waiting. It starts by itself once it is.</div>}
      <section className="panel">
        <div className="cp-progress-head">
          <span className={`cp-status cp-status-${c.status}`}>{campaignStatusLabels[c.status]}</span>
          <span>
            {n.total - n.queued} of {n.total} done
          </span>
        </div>
        <div className="cp-bar" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label="Progress">
          <span style={{ width: `${pct}%` }} />
        </div>
        <div className="tiles cp-tiles">
          {(
            [
              ["Sent", n.sent, "sent"],
              ["Waiting", n.queued, "queued"],
              ["Failed", n.failed, "failed"],
              ["Skipped", n.skipped, "skipped"],
              ["Cancelled", n.cancelled, "cancelled"],
              ["Unsubscribed", n.unsubscribed, "unsubscribed"],
            ] as const
          ).map(([label, v, key]) => (
            <button key={key} className={`tile cp-tile${filter === key ? " on" : ""}`} onClick={() => (setFilter(filter === key ? "" : key), setPg(1))}>
              <div className="tile-label">{label}</div>
              <div className="tile-value">{v}</div>
            </button>
          ))}
        </div>
      </section>
      <section className="panel">
        <h2>The message</h2>
        {c.channel === "email" && <div className="mg-preview-subject">{c.subject}</div>}
        <pre className="mg-body">{c.body}</pre>
      </section>
      <section className="panel">
        <h2>
          People{filter && ` · ${filter === "unsubscribed" ? "Unsubscribed" : recipientStatus[filter]}`} {list && `(${list.total})`}
        </h2>
        {!list ? (
          <p className="muted">Loading…</p>
        ) : list.items.length === 0 ? (
          <p className="muted">Nobody here.</p>
        ) : (
          <ul className="mg-list">
            {list.items.map((r) => (
              <li key={r.id} className="mg-row">
                <div className="mg-main">
                  {r.enquiryId ? <Link href={`/admin/enquiries/${r.enquiryId}`}>{r.name || r.address}</Link> : <strong>{r.name || r.address}</strong>}
                  <div className="mg-meta">
                    <span className={`mg-status mg-status-${r.status === "queued" ? "queued" : r.status}`}>{recipientStatus[r.status] ?? r.status}</span>
                    <span>{r.address}</span>
                    {r.sentAt && <span>{formatDateTime(r.sentAt)}</span>}
                    {r.unsubscribedAt && <span className="mg-status-failed">Unsubscribed {formatDateTime(r.unsubscribedAt)}</span>}
                  </div>
                  {r.error && <div className="mg-error">{r.error}</div>}
                </div>
              </li>
            ))}
          </ul>
        )}
        {list && list.total > list.pageSize && <Pager page={list.page} pageSize={list.pageSize} total={list.total} onPage={setPg} />}
      </section>
    </>
  );
}
