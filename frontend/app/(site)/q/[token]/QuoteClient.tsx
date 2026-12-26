"use client";

import { useEffect, useState } from "react";
import QuoteView from "@/components/quote/QuoteView";
import type { QuotePage } from "@/lib/quotes";

export default function QuoteClient({ token }: { token: string }) {
  const [page, setPage] = useState<QuotePage | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    fetch(`/api/quotes/${encodeURIComponent(token)}`, { cache: "no-store" })
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.error || "This quote couldn't be loaded.");
        setPage(data as QuotePage);
      })
      .catch((e) => setError(e instanceof Error ? e.message : "This quote couldn't be loaded."));
  }, [token]);

  async function respond(t: string, response: string, note: string) {
    const res = await fetch(`/api/quotes/${encodeURIComponent(t)}/respond`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ response, note }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.fields?.note || data.error || "Couldn't send. Please try again.");
  }

  if (error)
    return (
      <div className="qv-card qv-missing">
        <h1>Quote not found</h1>
        <p>{error} Please check the link, or contact us for a new one.</p>
      </div>
    );
  if (!page) return <p className="qv-loading">Loading your estimate…</p>;
  return <QuoteView page={page} onRespond={respond} />;
}
