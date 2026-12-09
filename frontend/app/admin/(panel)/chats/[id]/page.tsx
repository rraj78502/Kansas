"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import RichText from "@/components/RichText";
import { adminApi, formatDateTime, type ChatSummary } from "@/lib/admin";

export default function ChatPage() {
  const { id } = useParams<{ id: string }>();
  const [c, setC] = useState<ChatSummary | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    adminApi<ChatSummary>(`/chats/${id}`).then(setC).catch((e) => setError(e.message));
  }, [id]);
  const back = <Link href="/admin/chats" className="back-link"><Icon name="arrowLeft" size={16} /> All chats</Link>;
  if (!c) return <>{back}{error ? <div className="alert alert-error">{error}</div> : <div className="loading">Loading…</div>}</>;
  return (
    <>
      {back}
      <div className="admin-head">
        <div>
          <h1>Chat</h1>
          <p>{c.studentName || c.studentEmail ? `${c.studentName} ${c.studentEmail ? `(${c.studentEmail})` : ""}` : "Website visitor (not signed in)"} · started {formatDateTime(c.createdAt)}</p>
        </div>
      </div>
      <section className="panel admin-chat">
        {(c.messages ?? []).map((m, i) => (
          <div key={i} className={`admin-chat-msg ${m.role}`}>
            <span className="who">{m.role === "user" ? "Visitor" : "AI assistant"} · {formatDateTime(m.createdAt)}</span>
            {m.role === "assistant" ? <RichText text={m.content} /> : <p>{m.content}</p>}
          </div>
        ))}
      </section>
    </>
  );
}
