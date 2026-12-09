"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import type { GuideLink } from "@/lib/content";

const day = (iso: string) => new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric" }).format(new Date(iso.length === 10 ? iso + "T00:00:00" : iso));

export default function GuideList({ guides, topics }: { guides: GuideLink[]; topics: Record<string, string> }) {
  const [q, setQ] = useState("");
  const [topic, setTopic] = useState("");
  const used = useMemo(() => [...new Set(guides.map((g) => g.topic))], [guides]);
  const shown = guides.filter(
    (g) => (!topic || g.topic === topic) && (!q || (g.title + " " + g.summary).toLowerCase().includes(q.toLowerCase())),
  );
  return (
    <>
      <div className="guide-filters">
        <input type="search" placeholder="Search guides…" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Search guides" />
        {used.length > 1 && (
          <div className="filter-chips" role="group" aria-label="Topic">
            <button className={!topic ? "active" : ""} onClick={() => setTopic("")}>
              All
            </button>
            {used.map((t) => (
              <button key={t} className={topic === t ? "active" : ""} onClick={() => setTopic(t)}>
                {topics[t] ?? t}
              </button>
            ))}
          </div>
        )}
      </div>
      {shown.length === 0 ? (
        <p className="muted-text">No guides match. Try another search, or ask our counsellors.</p>
      ) : (
        <div className="guide-grid">
          {shown.map((g) => (
            <Link key={g.slug} href={`/guides/${g.slug}`} className="guide-card">
              <span className="guide-topic">{topics[g.topic] ?? g.topic}</span>
              <h2>{g.title}</h2>
              {g.summary && <p>{g.summary}</p>}
              <span className="guide-meta">
                {g.minutes} min read · {g.verifiedOn ? `Checked ${day(g.verifiedOn)}` : `Updated ${day(g.updatedAt)}`}
              </span>
            </Link>
          ))}
        </div>
      )}
    </>
  );
}
