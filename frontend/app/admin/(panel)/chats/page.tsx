"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import Pager from "@/components/admin/Pager";
import { adminApi, formatDateTime, type ChatSummary, type Paged } from "@/lib/admin";

export default function ChatsPage() {
  const [data, setData] = useState<Paged<ChatSummary> | null>(null);
  const [page, setPage] = useState(1);
  const [error, setError] = useState("");
  useEffect(() => {
    adminApi<Paged<ChatSummary>>(`/chats?page=${page}`).then(setData).catch((e) => setError(e.message));
  }, [page]);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>AI chats</h1>
          <p>Conversations with the AI assistant on the website. Review them to spot wrong answers and common questions worth a guide.</p>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>First question</th>
              <th>Visitor</th>
              <th className="num">Messages</th>
              <th>Last message</th>
            </tr>
          </thead>
          <tbody>
            {!data ? (
              <tr><td colSpan={4} className="empty">Loading…</td></tr>
            ) : data.items.length === 0 ? (
              <tr><td colSpan={4} className="empty">No chats yet.</td></tr>
            ) : (
              data.items.map((c) => (
                <tr key={c.id} className="clickable" onClick={() => (window.location.href = `/admin/chats/${c.id}`)}>
                  <td>
                    <Link href={`/admin/chats/${c.id}`} onClick={(e) => e.stopPropagation()}>{c.preview || "(empty)"}</Link>
                  </td>
                  <td className="muted">{c.studentName || c.studentEmail || "Visitor"}</td>
                  <td className="num">{c.messageCount}</td>
                  <td className="muted">{formatDateTime(c.updatedAt)}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {data && data.total > data.pageSize && <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={setPage} />}
    </>
  );
}
