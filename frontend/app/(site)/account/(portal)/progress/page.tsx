"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import ScoreChart from "@/components/account/ScoreChart";
import { scoreBand, studentApi, type InterviewKind } from "@/lib/student";

type P = { sessionId: number; date: string; score: number };
type Progress = { overall: P[]; categories: Record<string, P[]>; kinds: InterviewKind[] };

export default function ProgressPage() {
  const [data, setData] = useState<Progress | null>(null);
  const [kindBy, setKindBy] = useState<Record<number, string>>({});
  useEffect(() => {
    studentApi<Progress>("/progress").then(setData).catch(() => {});
    studentApi<{ items: { id: number; kind: string }[] }>("/practice")
      .then((d) => setKindBy(Object.fromEntries(d.items.map((s) => [s.id, s.kind]))))
      .catch(() => {});
  }, []);
  if (!data) return <p className="muted-text">Loading…</p>;

  const kindName = (k: string) => data.kinds.find((x) => x.key === k)?.name ?? k;
  if (data.overall.length === 0) {
    return (
      <div className="account-narrow">
        <h1>Your progress</h1>
        <p className="muted-text">Finish a practice session to see your scores here.</p>
        <Link className="btn btn-primary" href="/account/practice">
          Start practising
        </Link>
      </div>
    );
  }
  const points = data.overall.map((p) => ({ ...p, label: kindName(kindBy[p.sessionId] ?? "") }));
  const latest = points.at(-1)!.score;
  const first = points[0].score;
  const best = Math.max(...points.map((p) => p.score));

  // Latest score and change per topic, weakest first.
  const topics = Object.entries(data.categories)
    .map(([key, ps]) => {
      const [kind, cat] = key.split("/");
      const k = data.kinds.find((x) => x.key === kind);
      return {
        key,
        kind: k?.name ?? kind,
        label: k?.categories.find((c) => c.key === cat)?.label ?? cat,
        latest: ps.at(-1)!.score,
        change: ps.length > 1 ? ps.at(-1)!.score - ps[0].score : null,
      };
    })
    .sort((a, b) => a.latest - b.latest);

  return (
    <div>
      <h1>Your progress</h1>
      <div className="stat-row">
        <div className="stat-tile">
          <span>Latest score</span>
          <strong>{latest.toFixed(1)}</strong>
          <em className={`band band-${scoreBand(latest).tone}`}>{scoreBand(latest).label}</em>
        </div>
        <div className="stat-tile">
          <span>Best score</span>
          <strong>{best.toFixed(1)}</strong>
        </div>
        <div className="stat-tile">
          <span>Since your first session</span>
          <strong>
            {latest - first >= 0 ? "+" : "−"}
            {Math.abs(latest - first).toFixed(1)}
          </strong>
        </div>
        <div className="stat-tile">
          <span>Sessions scored</span>
          <strong>{points.length}</strong>
        </div>
      </div>
      <div className="account-card">
        <ScoreChart points={points} />
      </div>
      <div className="account-card">
        <h2>By topic</h2>
        <p className="muted-text">Your latest score in each topic, weakest first. Practise these with a topic drill.</p>
        <div className="cat-scores">
          {topics.map((t) => (
            <div key={t.key}>
              <span>
                {t.label}
                <small>{t.kind}</small>
              </span>
              <div className="progress-bar">
                <span style={{ width: `${t.latest * 10}%` }} />
              </div>
              <strong>
                {t.latest.toFixed(1)}
                {t.change !== null && t.change !== 0 && (
                  <small className={t.change > 0 ? "up" : "down"}>
                    {t.change > 0 ? "▲" : "▼"} {Math.abs(t.change).toFixed(1)}
                  </small>
                )}
              </strong>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
