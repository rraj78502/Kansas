"use client";

import { useState } from "react";
import { formatNumber } from "@/lib/admin";

type Day = { day: string; count: number };

const W = 720;
const H = 220;
const PAD = { top: 12, right: 8, bottom: 26, left: 32 };
const MAX_BAR = 24;

function niceMax(n: number) {
  if (n <= 4) return 4;
  const step = Math.pow(10, Math.floor(Math.log10(n)));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * step >= n) return m * step;
  return 10 * step;
}

const dayFmt = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", timeZone: "UTC" });
const fullFmt = new Intl.DateTimeFormat("en-GB", { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" });
const parse = (d: string) => new Date(`${d}T00:00:00Z`);

/** Enquiries per day (or per week): single-series column chart with per-bar hover and a table view. */
export default function DailyChart({
  data,
  title = "Enquiries per day",
  note = "Last 30 days",
  weekly = false,
}: {
  data: Day[];
  title?: string;
  note?: string;
  weekly?: boolean;
}) {
  const [hover, setHover] = useState<number | null>(null);
  const [asTable, setAsTable] = useState(false);

  const max = niceMax(Math.max(0, ...data.map((d) => d.count)));
  const ticks = [0, max / 4, max / 2, (3 * max) / 4, max].filter((t) => Number.isInteger(t));
  const plotW = W - PAD.left - PAD.right;
  const plotH = H - PAD.top - PAD.bottom;
  const slot = plotW / data.length;
  const barW = Math.min(MAX_BAR, slot - 2); // at least a 2px gap between bars
  const y = (v: number) => PAD.top + plotH - (v / max) * plotH;
  const total = data.reduce((s, d) => s + d.count, 0);
  const when = (d: string) => (weekly ? `Week from ${dayFmt.format(parse(d))}` : fullFmt.format(parse(d)));

  return (
    <div>
      <div className="panel-head">
        <div>
          <h2>{title}</h2>
          <span className="muted">
            {note} · {formatNumber(total)} total · Nepal time
          </span>
        </div>
        <button className="link-btn" onClick={() => setAsTable((t) => !t)}>
          {asTable ? "View as chart" : "View as table"}
        </button>
      </div>

      {asTable ? (
        <div className="table-wrap" style={{ maxHeight: 260, overflowY: "auto" }}>
          <table>
            <thead>
              <tr>
                <th>{weekly ? "Week from" : "Date"}</th>
                <th className="num">Enquiries</th>
              </tr>
            </thead>
            <tbody>
              {[...data].reverse().map((d) => (
                <tr key={d.day}>
                  <td>{weekly ? dayFmt.format(parse(d.day)) : fullFmt.format(parse(d.day))}</td>
                  <td className="num">{d.count}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="chart-wrap">
          <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`Column chart: ${title}, ${note}, ${total} in total`}>
            {ticks.map((t) => (
              <g key={t}>
                <line className="grid-line" x1={PAD.left} x2={W - PAD.right} y1={y(t)} y2={y(t)} />
                <text className="axis-label" x={PAD.left - 8} y={y(t)} dy="0.32em" textAnchor="end">
                  {t}
                </text>
              </g>
            ))}
            {data.map((d, i) => {
              const cx = PAD.left + slot * i + slot / 2;
              const top = y(d.count);
              const h = PAD.top + plotH - top;
              const r = Math.min(4, h, barW / 2);
              const x0 = cx - barW / 2;
              const base = PAD.top + plotH;
              // 4px rounded data-end, square at the baseline
              const path =
                h > 0
                  ? `M${x0},${base} V${top + r} Q${x0},${top} ${x0 + r},${top} H${x0 + barW - r} Q${x0 + barW},${top} ${x0 + barW},${top + r} V${base} Z`
                  : "";
              const showLabel = i % 5 === 0 || i === data.length - 1;
              return (
                <g
                  key={d.day}
                  className="col"
                  tabIndex={0}
                  aria-label={`${when(d.day)}: ${d.count} enquiries`}
                  onMouseEnter={() => setHover(i)}
                  onMouseLeave={() => setHover(null)}
                  onFocus={() => setHover(i)}
                  onBlur={() => setHover(null)}
                >
                  <rect className="hit" x={PAD.left + slot * i} y={PAD.top} width={slot} height={plotH} />
                  {path && <path className="bar" d={path} />}
                  {showLabel && (
                    <text className="axis-label" x={cx} y={H - 6} textAnchor="middle">
                      {dayFmt.format(parse(d.day))}
                    </text>
                  )}
                </g>
              );
            })}
          </svg>
          {hover !== null && (
            <div
              className="chart-tip"
              style={{
                left: `${((PAD.left + slot * hover + slot / 2) / W) * 100}%`,
                top: `${(y(data[hover].count) / H) * 100}%`,
              }}
            >
              {when(data[hover].day)}: <strong>{data[hover].count}</strong>{" "}
              {data[hover].count === 1 ? "enquiry" : "enquiries"}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
