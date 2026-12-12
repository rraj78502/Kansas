"use client";

import { useState } from "react";
import type { Chart as ChartData } from "@/lib/ielts";

// Writing Task 1 visuals: line, bar, pie or table, drawn from data so the
// task and the AI marker see the same numbers. Colours are the validated
// categorical order (see app/ielts/ielts.css --viz-1…8), never cycled.

const W = 640;
const H = 340;
const pad = { l: 56, r: 16, t: 16, b: 48 };

const fmt = (v: number) => (Math.abs(v) >= 1000 ? v.toLocaleString("en-GB") : String(Math.round(v * 100) / 100));

function niceMax(v: number) {
  if (v <= 0) return 1;
  const p = Math.pow(10, Math.floor(Math.log10(v)));
  for (const m of [1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10]) if (m * p >= v) return m * p;
  return 10 * p;
}

type Tip = { x: number; y: number; text: string } | null;

export default function Chart({ chart }: { chart: ChartData }) {
  const [tip, setTip] = useState<Tip>(null);
  const unit = chart.unit ? ` ${chart.unit}` : "";
  const tipText = (s: string, c: string, v: number) => `${s ? `${s}, ` : ""}${c}: ${fmt(v)}${unit}`;

  if (chart.type === "table") {
    return (
      <figure className="ic-figure">
        <figcaption>{chart.title}</figcaption>
        <div className="iq-table-wrap">
          <table className="iq-table ic-table">
            <thead>
              <tr>
                <th>{chart.xLabel ?? ""}</th>
                {chart.series.map((s) => (
                  <th key={s.name}>{s.name}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {chart.categories.map((c, i) => (
                <tr key={c}>
                  <th scope="row">{c}</th>
                  {chart.series.map((s) => (
                    <td key={s.name}>{fmt(s.values[i])}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {chart.unit && <p className="ic-unit">Figures in {chart.unit}</p>}
      </figure>
    );
  }

  const legend = chart.series.length > 1 && chart.type !== "pie" && (
    <ul className="ic-legend">
      {chart.series.map((s, i) => (
        <li key={s.name}>
          <span className={`ic-key viz-${i + 1}`} /> {s.name}
        </li>
      ))}
    </ul>
  );

  let body: React.ReactNode;
  if (chart.type === "pie") {
    const s = chart.series[0];
    const total = s.values.reduce((a, b) => a + Math.max(0, b), 0) || 1;
    const cx = 170;
    const cy = H / 2;
    const r = 130;
    let angle = -Math.PI / 2;
    body = (
      <>
        <g>
          {s.values.map((v, i) => {
            const a = (Math.max(0, v) / total) * Math.PI * 2;
            const x1 = cx + r * Math.cos(angle);
            const y1 = cy + r * Math.sin(angle);
            const x2 = cx + r * Math.cos(angle + a);
            const y2 = cy + r * Math.sin(angle + a);
            const mid = angle + a / 2;
            angle += a;
            const d = a >= Math.PI * 2 - 1e-6 ? `M${cx - r},${cy}a${r},${r} 0 1,0 ${2 * r},0a${r},${r} 0 1,0 ${-2 * r},0` : `M${cx},${cy}L${x1},${y1}A${r},${r} 0 ${a > Math.PI ? 1 : 0} 1 ${x2},${y2}Z`;
            return (
              <path
                key={i}
                d={d}
                className={`viz-fill-${(i % 8) + 1} ic-slice`}
                onMouseEnter={() => setTip({ x: cx + (r / 1.6) * Math.cos(mid), y: cy + (r / 1.6) * Math.sin(mid), text: tipText("", chart.categories[i], v) })}
                onMouseLeave={() => setTip(null)}
              />
            );
          })}
        </g>
        <g className="ic-pie-legend">
          {chart.categories.map((c, i) => (
            <g key={c} transform={`translate(340, ${40 + i * 28})`}>
              <rect width="14" height="14" rx="3" className={`viz-fill-${(i % 8) + 1}`} />
              <text x="22" y="12">
                {c}: {fmt(s.values[i])}
                {unit}
              </text>
            </g>
          ))}
        </g>
      </>
    );
  } else {
    const all = chart.series.flatMap((s) => s.values);
    const min = Math.min(0, ...all);
    const max = niceMax(Math.max(...all) * 1.05);
    // Line charts name each series at its end, so leave room on the right.
    const direct = chart.type === "line" && chart.series.length <= 4;
    const right = direct ? 118 : pad.r;
    const iw = W - pad.l - right;
    const ih = H - pad.t - pad.b;
    const y = (v: number) => pad.t + ih - ((v - min) / (max - min)) * ih;
    const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => min + f * (max - min));
    const n = chart.categories.length;
    const band = iw / n;
    const grid = (
      <g className="ic-grid">
        {ticks.map((t) => (
          <g key={t}>
            <line x1={pad.l} x2={pad.l + iw} y1={y(t)} y2={y(t)} />
            <text x={pad.l - 8} y={y(t) + 4} textAnchor="end">
              {fmt(t)}
            </text>
          </g>
        ))}
        {chart.categories.map((c, i) => (
          <text key={c} x={pad.l + band * i + band / 2} y={H - pad.b + 18} textAnchor="middle">
            {c}
          </text>
        ))}
        {chart.xLabel && (
          <text x={pad.l + iw / 2} y={H - 8} textAnchor="middle" className="ic-axis-label">
            {chart.xLabel}
          </text>
        )}
      </g>
    );
    if (chart.type === "bar") {
      const k = chart.series.length;
      const gw = band * 0.72;
      const bw = Math.max(4, (gw - 2 * (k - 1)) / k);
      body = (
        <>
          {grid}
          {chart.series.map((s, si) =>
            s.values.map((v, i) => {
              const x = pad.l + band * i + (band - gw) / 2 + si * (bw + 2);
              const top = y(Math.max(0, v));
              const h = Math.abs(y(v) - y(0));
              const rr = Math.min(4, bw / 2, h);
              // Rounded data end, square at the baseline.
              const d = `M${x},${top + h}V${top + rr}Q${x},${top} ${x + rr},${top}H${x + bw - rr}Q${x + bw},${top} ${x + bw},${top + rr}V${top + h}Z`;
              return (
                <path
                  key={`${si}-${i}`}
                  d={d}
                  className={`viz-fill-${(si % 8) + 1}`}
                  onMouseEnter={() => setTip({ x: x + bw / 2, y: top, text: tipText(k > 1 ? s.name : "", chart.categories[i], v) })}
                  onMouseLeave={() => setTip(null)}
                />
              );
            }),
          )}
        </>
      );
    } else {
      const x = (i: number) => pad.l + band * i + band / 2;
      // End labels: start at each line's last value, then push apart so none overlap.
      const labels = chart.series
        .map((s, si) => ({ si, name: s.name, y: y(s.values[s.values.length - 1]) }))
        .sort((a, b) => a.y - b.y);
      for (let i = 1; i < labels.length; i++) labels[i].y = Math.max(labels[i].y, labels[i - 1].y + 15);
      const overflow = labels.length ? labels[labels.length - 1].y - (pad.t + ih) : 0;
      if (overflow > 0) for (const l of labels) l.y -= overflow;
      const labelY = new Map(labels.map((l) => [l.si, l.y]));
      body = (
        <>
          {grid}
          {chart.series.map((s, si) => (
            <g key={s.name} className={`viz-${(si % 8) + 1}`}>
              <polyline className="ic-line" points={s.values.map((v, i) => `${x(i)},${y(v)}`).join(" ")} />
              {s.values.map((v, i) => (
                <circle
                  key={i}
                  cx={x(i)}
                  cy={y(v)}
                  r={4}
                  className="ic-dot"
                  onMouseEnter={() => setTip({ x: x(i), y: y(v), text: tipText(s.name, chart.categories[i], v) })}
                  onMouseLeave={() => setTip(null)}
                />
              ))}
              {direct && (
                <text className="ic-direct" x={x(s.values.length - 1) + 10} y={(labelY.get(si) ?? 0) + 4}>
                  {s.name}
                </text>
              )}
            </g>
          ))}
        </>
      );
    }
  }

  return (
    <figure className="ic-figure">
      <figcaption>
        {chart.title}
        {chart.unit && chart.type !== "pie" && <span className="ic-unit"> ({chart.unit})</span>}
      </figcaption>
      {legend}
      <div className="ic-wrap">
        <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={chart.title}>
          {body}
        </svg>
        {tip && (
          <span className="ic-tip" style={{ left: `${(tip.x / W) * 100}%`, top: `${(tip.y / H) * 100}%` }}>
            {tip.text}
          </span>
        )}
      </div>
      <table className="sr-only">
        <caption>{chart.title}</caption>
        <thead>
          <tr>
            <th>Category</th>
            {chart.series.map((s) => (
              <th key={s.name}>{s.name}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {chart.categories.map((c, i) => (
            <tr key={c}>
              <th>{c}</th>
              {chart.series.map((s) => (
                <td key={s.name}>{s.values[i]}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
