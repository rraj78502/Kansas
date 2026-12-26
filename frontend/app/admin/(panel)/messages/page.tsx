"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import Pager from "@/components/admin/Pager";
import { MessageRow } from "@/components/admin/messages/Messages";
import { adminApi, can, messageStatusLabels, type SentMessage } from "@/lib/admin";

type Resp = { items: SentMessage[]; total: number; page: number; pageSize: number; email: boolean; sms: boolean };

export default function MessagesPage() {
  const { user } = useAdmin();
  const [f, setF] = useState({ status: "", channel: "", q: "", page: 1 });
  const [data, setData] = useState<Resp | null>(null);
  const [error, setError] = useState("");
  const load = useCallback(() => {
    if (!can(user, "messages.send")) return;
    const qs = new URLSearchParams({ page: String(f.page), pageSize: "30" });
    if (f.status) qs.set("status", f.status);
    if (f.channel) qs.set("channel", f.channel);
    if (f.q) qs.set("q", f.q);
    adminApi<Resp>(`/messages?${qs}`)
      .then(setData)
      .catch((e) => setError(e.message));
  }, [f, user]);
  useEffect(() => {
    const t = setTimeout(load, f.q ? 300 : 0);
    return () => clearTimeout(t);
  }, [load, f.q]);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Messages</h1>
          <p>Every email and SMS staff have sent to students. To write one, open the student&apos;s enquiry.</p>
        </div>
        <Link className="btn btn-light" href="/admin/messages/templates">
          Templates
        </Link>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {data && (!data.email || !data.sms) && (
        <div className="alert alert-warn">
          {!data.email && !data.sms ? "Email and SMS are" : !data.email ? "Email is" : "SMS is"} not set up on the server yet. Messages written now wait (up to 7 days) and go out once it is.
        </div>
      )}
      {!can(user, "messages.send") ? (
        <p className="muted">You can manage templates. Sending messages needs the “Email and SMS” permission.</p>
      ) : (
        <>
          <div className="toolbar">
            <input type="search" placeholder="Search name, address or subject" aria-label="Search messages" value={f.q} onChange={(e) => setF({ ...f, q: e.target.value, page: 1 })} />
            <select aria-label="Channel" value={f.channel} onChange={(e) => setF({ ...f, channel: e.target.value, page: 1 })}>
              <option value="">Email and SMS</option>
              <option value="email">Email</option>
              <option value="sms">SMS</option>
            </select>
            <select aria-label="Status" value={f.status} onChange={(e) => setF({ ...f, status: e.target.value, page: 1 })}>
              <option value="">Any status</option>
              {Object.entries(messageStatusLabels).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </div>
          <section className="panel">
            {!data ? (
              <p className="muted">Loading…</p>
            ) : data.items.length === 0 ? (
              <p className="muted">No messages{f.q || f.status || f.channel ? " match" : " yet"}.</p>
            ) : (
              <ul className="mg-list">
                {data.items.map((m) => (
                  <MessageRow key={m.id} m={m} showName onChange={load} />
                ))}
              </ul>
            )}
            {data && data.total > data.pageSize && <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={(p) => setF({ ...f, page: p })} />}
          </section>
        </>
      )}
    </>
  );
}
