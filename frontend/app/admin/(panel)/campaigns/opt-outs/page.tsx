"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import Pager from "@/components/admin/Pager";
import { AdminApiError, adminApi, can, formatDateTime, type OptOut } from "@/lib/admin";

type Resp = { items: OptOut[]; total: number; page: number; pageSize: number };

export default function OptOutsPage() {
  const { user } = useAdmin();
  const [q, setQ] = useState("");
  const [pg, setPg] = useState(1);
  const [data, setData] = useState<Resp | null>(null);
  const [f, setF] = useState({ address: "", note: "" });
  const [fields, setFields] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState("");
  const load = useCallback(() => {
    adminApi<Resp>(`/opt-outs?page=${pg}&pageSize=50${q ? `&q=${encodeURIComponent(q)}` : ""}`).then(setData);
  }, [q, pg]);
  useEffect(() => {
    const t = setTimeout(load, q ? 300 : 0);
    return () => clearTimeout(t);
  }, [load, q]);

  return (
    <>
      <Link href="/admin/campaigns" className="back-link">
        ← Campaigns
      </Link>
      <div className="admin-head">
        <div>
          <h1>Do-not-contact list</h1>
          <p>Campaigns never go to these addresses. People who click “unsubscribe” are added automatically; add anyone who asks you to stop.</p>
        </div>
      </div>
      {msg && <div className="alert alert-ok">{msg}</div>}
      <section className="panel">
        <h2>Add</h2>
        <form
          className="form-row cp-add"
          onSubmit={async (e) => {
            e.preventDefault();
            setFields({});
            try {
              const r = await adminApi<{ address: string }>("/opt-outs", { method: "POST", body: f });
              setMsg(`${r.address} added.`);
              setF({ address: "", note: "" });
              load();
            } catch (err) {
              if (err instanceof AdminApiError) setFields(err.fields);
            }
          }}
        >
          <div className="field">
            <label htmlFor="oo-address">Email or Nepali mobile</label>
            <input id="oo-address" value={f.address} onChange={(e) => setF({ ...f, address: e.target.value })} />
            {fields.address && <span className="field-error">{fields.address}</span>}
          </div>
          <div className="field">
            <label htmlFor="oo-note">Note (optional)</label>
            <input id="oo-note" value={f.note} maxLength={200} placeholder="e.g. Asked on the phone" onChange={(e) => setF({ ...f, note: e.target.value })} />
          </div>
          <button className="btn btn-primary">Add</button>
        </form>
      </section>
      <div className="toolbar">
        <input type="search" placeholder="Search" aria-label="Search the list" value={q} onChange={(e) => (setQ(e.target.value), setPg(1))} />
      </div>
      <section className="panel">
        {!data ? (
          <p className="muted">Loading…</p>
        ) : data.items.length === 0 ? (
          <p className="muted">Nobody on the list{q ? " matches" : " yet"}.</p>
        ) : (
          <ul className="mg-list">
            {data.items.map((o) => (
              <li key={o.id} className="mg-row">
                <span className={`mg-ch mg-ch-${o.channel}`}>{o.channel === "sms" ? "SMS" : "Email"}</span>
                <div className="mg-main">
                  <strong>{o.address}</strong>
                  <div className="mg-meta">
                    <span>{o.via === "link" ? "Unsubscribed with the link" : `Added by ${o.byName || "staff"}`}</span>
                    <span>{formatDateTime(o.createdAt)}</span>
                    {o.note && <span>{o.note}</span>}
                  </div>
                </div>
                {can(user, "campaigns.manage") && (
                  <div className="mg-actions">
                    <button
                      className="link-btn"
                      onClick={async () => {
                        if (!window.confirm(`Remove ${o.address}? Only do this if they asked to hear from us again.`)) return;
                        await adminApi(`/opt-outs/${o.id}`, { method: "DELETE" });
                        setMsg(`${o.address} removed.`);
                        load();
                      }}
                    >
                      Remove
                    </button>
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
        {data && data.total > data.pageSize && <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={setPg} />}
      </section>
    </>
  );
}
