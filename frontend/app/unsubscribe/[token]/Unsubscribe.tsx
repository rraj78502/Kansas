"use client";

import { useEffect, useState } from "react";

type Info = { address: string; channel: "email" | "sms"; done: boolean };

// Asks before unsubscribing: mail scanners open links, and must not unsubscribe people.
export default function Unsubscribe({ token }: { token: string }) {
  const [info, setInfo] = useState<Info | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    fetch(`/api/unsubscribe/${encodeURIComponent(token)}`, { cache: "no-store" })
      .then(async (r) => (r.ok ? setInfo(await r.json()) : setError("This link doesn't work. It may have been copied incompletely.")))
      .catch(() => setError("We couldn't load this page. Please try again."));
  }, [token]);

  async function confirm() {
    setBusy(true);
    try {
      const r = await fetch(`/api/unsubscribe/${encodeURIComponent(token)}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" });
      if (!r.ok) throw new Error();
      setInfo(info && { ...info, done: true });
    } catch {
      setError("Something went wrong. Please try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="ci-card">
      <p className="ci-kicker">Kansas Study Consulting</p>
      {error ? (
        <>
          <h1>Unsubscribe</h1>
          <p>{error}</p>
        </>
      ) : !info ? (
        <p className="ci-loading">Loading…</p>
      ) : info.done ? (
        <>
          <h1>You&apos;re unsubscribed</h1>
          <p>
            We won&apos;t send group {info.channel === "sms" ? "messages" : "emails"} to <strong>{info.address}</strong> any more. If you have an application with us, your counsellor can still contact
            you about it.
          </p>
        </>
      ) : (
        <>
          <h1>Unsubscribe?</h1>
          <p>
            Stop group {info.channel === "sms" ? "messages" : "emails"} such as intake news and events to <strong>{info.address}</strong>.
          </p>
          <button className="ci-submit" onClick={confirm} disabled={busy}>
            {busy ? "Unsubscribing…" : "Unsubscribe"}
          </button>
        </>
      )}
    </div>
  );
}
