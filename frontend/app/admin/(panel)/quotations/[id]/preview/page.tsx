"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import QuoteView from "@/components/quote/QuoteView";
import { adminApi } from "@/lib/admin";
import type { QuotePage } from "@/lib/quotes";

/** Exactly what the lead sees, without counting a view. Drafts show today's rates. */
export default function QuotePreview() {
  const { id } = useParams<{ id: string }>();
  const [page, setPage] = useState<QuotePage | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    adminApi<QuotePage>(`/quotations/${id}/preview`)
      .then(setPage)
      .catch((e) => setError(e.message));
  }, [id]);
  if (error) return <div className="alert alert-error">{error}</div>;
  if (!page) return <div className="loading">Loading…</div>;
  return (
    <div className="qv-preview">
      <div className="alert qv-preview-note">
        Preview: this is what the lead sees. The reply buttons are hidden here. <Link href={`/admin/quotations/${id}`}>Back to the quote</Link>
      </div>
      <QuoteView page={page} />
    </div>
  );
}
