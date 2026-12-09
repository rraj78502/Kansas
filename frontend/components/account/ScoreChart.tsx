"use client";

import { useState } from "react";
import { formatDay } from "@/lib/student";

export type Point = { sessionId: number; date: string; score: number; label: string };

const W = 720;
const H = 240;
const PAD = { top: 14, right: 16, bottom: 28, left: 30 };
const TICKS = [0, 2, 4, 6, 8, 10];

/** Overall practice score per session: single-series line (fixed 0–10 axis), hover tooltip and table view. */
export default function ScoreChart({ points }: { points: Point[] }) {
  const [hover, setHover] = useState<number | null>(null);
  const [asTable, setAsTable] = useState(false);
  const plotW = W - PAD.left - PAD.right;
  const plotH = H - PAD.top - PAD.bottom;
  const x = (i: number) => PAD.left + (points.length === 1 ? plotW / 2 : (i / (points.length - 1)) * plotW);
  const y = (v: number) => PAD.top + plotH - (v / 10) * plotH;
  const line = points.map((p, i) => `${i ? "L" : "M"}${x(i)},${y(p.score)}`).join(" ");
  const every = Math.max(1, Math.ceil(points.length / 6));

  return (
    <div className="score-chart">
      <div className="panel-head">
        <div>
          <h2>Overall score by session</h2>
          <span className="muted-text">Out of 10 · 8 or more is interview-ready</span>
        </div>
        <button className="link-btn" onClick={() => setAsTable((t) => !t)}>
          {asTable ? "View as chart" : "View as table"}
        </button>
      </div>
      {asTable ? (
        <table className="simple-table">
          <thead>
            <tr>
              <th>Date</th>
              <th>Interview</th>
              <th className="num">Score</th>
            </tr>
          </thead>
          <tbody>
            {[...points].reverse().map((p) => (
              <tr key={p.sessionId}>
                <td>{formatDay(p.date)}</td>
                <td>{p.label}</td>
                <td className="num">{p.score.toFixed(1)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <div className="chart-wrap">
          <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`Line chart of ${points.length} practice scores, latest ${points.at(-1)?.score.toFixed(1)} out of 10`}>
            {TICKS.map((t) => (
              <g key={t}>
                <line className={t === 8 ? "ready-line" : "grid-line"} x1={PAD.left} x2={W - PAD.right} y1={y(t)} y2={y(t)} />
                <text className="axis-label" x={PAD.left - 8} y={y(t)} dy="0.32em" textAnchor="end">
                  {t}
                </text>
              </g>
            ))}
            <path className="series-line" d={line} />
            {hover !== null && <line className="crosshair" x1={x(hover)} x2={x(hover)} y1={PAD.top} y2={PAD.top + plotH} />}
            {points.map((p, i) => (
              <g
                key={p.sessionId}
                tabIndex={0}
                className="pt"
                aria-label={`${formatDay(p.date)}, ${p.label}: ${p.score.toFixed(1)}`}
                onMouseEnter={() => setHover(i)}
                onMouseLeave={() => setHover(null)}
                onFocus={() => setHover(i)}
                onBlur={() => setHover(null)}
              >
                <rect className="hit" x={x(i) - Math.max(10, plotW / points.length / 2)} y={PAD.top} width={Math.max(20, plotW / points.length)} height={plotH} />
                <circle className="marker" cx={x(i)} cy={y(p.score)} r={hover === i ? 6 : 4.5} />
                {(i % every === 0 || i === points.length - 1) && (
                  <text className="axis-label" x={x(i)} y={H - 8} textAnchor="middle">
                    {new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", timeZone: "Asia/Kathmandu" }).format(new Date(p.date))}
                  </text>
                )}
              </g>
            ))}
            <text className="axis-label ready-label" x={W - PAD.right} y={y(8) - 6} textAnchor="end">
              Ready
            </text>
          </svg>
          {hover !== null && (
            <div className="chart-tip" style={{ left: `${(x(hover) / W) * 100}%`, top: `${(y(points[hover].score) / H) * 100}%` }}>
              <strong>{points[hover].score.toFixed(1)}</strong> / 10
              <span>{points[hover].label}</span>
              <span>{formatDay(points[hover].date)}</span>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
