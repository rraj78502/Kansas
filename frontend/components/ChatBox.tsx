"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import Icon from "./Icon";
import RichText from "./RichText";

type Msg = { role: "user" | "assistant"; content: string };
const KEY = "kansas-chat";

const suggestions = [
  "How much money do I need for a UK student visa?",
  "IELTS or PTE: which is better for Australia?",
  "What is a pre-CAS interview and how do I prepare?",
  "Can I study in the UK with a gap after +2?",
];

export default function ChatBox({ companyName }: { companyName: string }) {
  const [messages, setMessages] = useState<Msg[]>([]);
  const [conversationId, setConversationId] = useState("");
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [remaining, setRemaining] = useState<number | null>(null);
  const [full, setFull] = useState(false);
  const endRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const id = localStorage.getItem(KEY);
    if (!id) return;
    fetch(`/api/chat/${id}`, { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (!d) return;
        setConversationId(id);
        setMessages(d.messages.map((m: Msg) => ({ role: m.role, content: m.content })));
        setRemaining(d.remaining);
        setFull(d.remaining === 0);
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
  }, [messages]);

  function newChat() {
    localStorage.removeItem(KEY);
    setConversationId("");
    setMessages([]);
    setRemaining(null);
    setFull(false);
    setError("");
  }

  async function send(text: string) {
    const message = text.trim();
    if (!message || busy) return;
    setInput("");
    setError("");
    setBusy(true);
    setMessages((m) => [...m, { role: "user", content: message }, { role: "assistant", content: "" }]);
    const fail = (msg: string) => {
      setError(msg);
      setMessages((m) => (m.at(-1)?.role === "assistant" && !m.at(-1)?.content ? m.slice(0, -1) : m));
    };
    try {
      const res = await fetch("/api/chat", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ conversationId, message }),
      });
      if (!res.ok || !res.body) {
        const d = await res.json().catch(() => ({}));
        if (d.chatFull) setFull(true);
        fail(d.error ?? "Something went wrong. Please try again.");
        return;
      }
      const reader = res.body.getReader();
      const dec = new TextDecoder();
      let buf = "";
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        buf += dec.decode(value, { stream: true });
        let i;
        while ((i = buf.indexOf("\n\n")) >= 0) {
          const chunk = buf.slice(0, i);
          buf = buf.slice(i + 2);
          let event = "message";
          let data = "";
          for (const line of chunk.split("\n")) {
            if (line.startsWith("event: ")) event = line.slice(7);
            else if (line.startsWith("data: ")) data += line.slice(6);
          }
          const d = data ? JSON.parse(data) : {};
          if (event === "start") {
            setConversationId(d.conversationId);
            localStorage.setItem(KEY, d.conversationId);
          } else if (event === "done") {
            setRemaining(d.remaining);
            if (d.remaining <= 0) setFull(true);
          } else if (event === "error") {
            fail(d.error);
          } else if (d.t) {
            setMessages((m) => {
              const copy = m.slice();
              const last = copy[copy.length - 1];
              copy[copy.length - 1] = { ...last, content: last.content + d.t };
              return copy;
            });
          }
        }
      }
    } catch {
      fail("Can't reach the server. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="chat">
      <div className="chat-head">
        <span className="chat-avatar" aria-hidden="true">
          <Icon name="sparkle" size={20} />
        </span>
        <div>
          <strong>{companyName} AI assistant</strong>
          <span>Answers in seconds · English or Nepali</span>
        </div>
        {messages.length > 0 && (
          <button className="link-btn" onClick={newChat} disabled={busy}>
            New chat
          </button>
        )}
      </div>
      <div className="chat-log" aria-live="polite">
        {messages.length === 0 ? (
          <div className="chat-empty">
            <p>Ask about courses, costs, English tests, visas or interviews. Try one of these:</p>
            <div className="chat-suggestions">
              {suggestions.map((s) => (
                <button key={s} onClick={() => send(s)}>
                  {s}
                </button>
              ))}
            </div>
          </div>
        ) : (
          messages.map((m, i) => (
            <div key={i} className={`chat-msg ${m.role}`}>
              {m.role === "assistant" ? m.content ? <RichText text={m.content} /> : <span className="typing" aria-label="Typing"><i /><i /><i /></span> : <p>{m.content}</p>}
            </div>
          ))
        )}
        <div ref={endRef} />
      </div>
      {error && (
        <p className="chat-error" role="alert">
          {error}
        </p>
      )}
      {full ? (
        <div className="chat-full">
          <p>This chat has reached its limit.</p>
          <button className="btn btn-primary" onClick={newChat}>
            Start a new chat
          </button>{" "}
          <Link className="btn btn-light" href="/contact#enquiry">
            Talk to a counsellor
          </Link>
        </div>
      ) : (
        <form
          className="chat-input"
          onSubmit={(e) => {
            e.preventDefault();
            send(input);
          }}
        >
          <textarea
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                send(input);
              }
            }}
            placeholder="Type your question…"
            rows={2}
            maxLength={1000}
            aria-label="Your question"
          />
          <button className="btn btn-primary" disabled={busy || !input.trim()} aria-label="Send">
            <Icon name="send" size={18} />
          </button>
        </form>
      )}
      <p className="chat-note">
        AI answers can be wrong, so check important details with the official website or a counsellor. Don&apos;t share passport or bank details here.
        {remaining !== null && !full && ` ${remaining} ${remaining === 1 ? "question" : "questions"} left in this chat.`}
      </p>
    </div>
  );
}
