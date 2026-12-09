"use client";

import { useCallback, useEffect, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import Pager from "@/components/admin/Pager";
import Icon from "@/components/Icon";
import { adminApi, formatDateTime, type Paged, type Subscriber } from "@/lib/admin";

export default function SubscribersPage() {
  const [data, setData] = useState<Paged<Subscriber> | null>(null);
  const [q, setQ] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [error, setError] = useState("");
  const [removing, setRemoving] = useState<Subscriber | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    const qs = new URLSearchParams({ q: query, page: String(page), pageSize: "25" });
    adminApi<Paged<Subscriber>>(`/subscribers?${qs}`)
      .then(setData)
      .catch((e) => setError(e.message));
  }, [query, page]);

  useEffect(load, [load]);

  useEffect(() => {
    const t = setTimeout(() => {
      setQuery(q.trim());
      setPage(1);
    }, 300);
    return () => clearTimeout(t);
  }, [q]);

  async function remove() {
    if (!removing) return;
    setBusy(true);
    try {
      await adminApi(`/subscribers/${removing.id}`, { method: "DELETE" });
      setRemoving(null);
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't remove.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Newsletter subscribers</h1>
          <p>People who signed up in the website footer.</p>
        </div>
        <a className="btn btn-light" href="/api/admin/subscribers/export" download>
          <Icon name="download" size={16} /> Export CSV
        </a>
      </div>
      <div className="toolbar">
        <input type="search" placeholder="Search email…" aria-label="Search subscribers" value={q} onChange={(e) => setQ(e.target.value)} />
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Email</th>
              <th>Subscribed</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {!data ? (
              <tr>
                <td colSpan={3} className="empty">
                  Loading…
                </td>
              </tr>
            ) : data.items.length === 0 ? (
              <tr>
                <td colSpan={3} className="empty">
                  {query ? "No subscribers match." : "No subscribers yet."}
                </td>
              </tr>
            ) : (
              data.items.map((s) => (
                <tr key={s.id}>
                  <td>
                    <a href={`mailto:${s.email}`}>{s.email}</a>
                  </td>
                  <td className="muted">{formatDateTime(s.createdAt)}</td>
                  <td className="num">
                    <button className="btn btn-danger btn-sm" onClick={() => setRemoving(s)}>
                      Remove
                    </button>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {data && data.total > 0 && <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={setPage} />}
      {removing && (
        <ConfirmDialog
          title="Remove subscriber?"
          message={`${removing.email} will no longer be on the newsletter list.`}
          confirmLabel="Remove"
          busy={busy}
          onConfirm={remove}
          onCancel={() => setRemoving(null)}
        />
      )}
    </>
  );
}
