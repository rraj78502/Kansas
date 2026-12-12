"use client";

import { useEffect, useRef } from "react";
import {
  ArcElement,
  BarController,
  BarElement,
  CategoryScale,
  Chart,
  LinearScale,
  PieController,
  Tooltip,
  type ChartConfiguration,
} from "chart.js";
import { formatNumber, type CountRow } from "@/lib/admin";

Chart.register(BarController, BarElement, CategoryScale, LinearScale, PieController, ArcElement, Tooltip);

const ink = "#0f172a";
const ink2 = "#64748b";
const grid = "#e7e7e7";
const font = { family: "inherit", size: 12 };

/** Draws config, rebuilding only when the data (not every re-render) changes. */
function useChart(config: ChartConfiguration | null, data: unknown) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const latest = useRef(config);
  latest.current = config;
  useEffect(() => {
    if (!canvas.current || !latest.current) return;
    const chart = new Chart(canvas.current, latest.current);
    return () => chart.destroy();
  }, [data]);
  return canvas;
}

/** Most visited pages: one series, so one colour and no legend. */
export function PagesChart({ rows }: { rows: CountRow[] }) {
  const config: ChartConfiguration<"bar"> | null = rows.length
    ? {
        type: "bar",
        data: {
          labels: rows.map((r) => r.label),
          datasets: [
            {
              label: "Visits",
              data: rows.map((r) => r.visits),
              backgroundColor: "#0e7490",
              hoverBackgroundColor: "#155e75",
              borderRadius: { topRight: 4, bottomRight: 4 },
              borderSkipped: "start",
              maxBarThickness: 18,
            },
          ],
        },
        options: {
          indexAxis: "y",
          maintainAspectRatio: false,
          animation: false,
          plugins: {
            legend: { display: false },
            tooltip: {
              callbacks: {
                label: (c) => {
                  const r = rows[c.dataIndex];
                  return ` ${formatNumber(r.visits)} visits · ${formatNumber(r.visitors)} visitors`;
                },
              },
            },
          },
          scales: {
            x: { beginAtZero: true, grid: { color: grid }, border: { display: false }, ticks: { color: ink2, font, precision: 0 } },
            y: { grid: { display: false }, border: { color: "#c2c2c2" }, ticks: { color: ink, font, autoSkip: false } },
          },
        },
      }
    : null;
  const canvas = useChart(config as ChartConfiguration | null, rows);
  if (!rows.length) return <p className="empty-note">No page visits in this period yet.</p>;
  return (
    <div className="chart-box" style={{ height: Math.max(160, rows.length * 34 + 40) }}>
      <canvas ref={canvas} role="img" aria-label={`Most visited pages: ${rows.map((r) => `${r.label} ${r.visits}`).join(", ")}`} />
    </div>
  );
}

// Fixed per device, so a filter never repaints them.
const deviceColors: Record<string, string> = { mobile: "#257de0", desktop: "#f47230", tablet: "#00b894" };
const deviceOrder = ["mobile", "desktop", "tablet"];
const deviceLabel = (d: string) => d.charAt(0).toUpperCase() + d.slice(1);

/** Mobile vs desktop vs tablet, by visitors, with a table beside it. */
export function DevicesChart({ rows }: { rows: CountRow[] }) {
  const ordered = deviceOrder.map((d) => rows.find((r) => r.label === d) ?? { label: d, visits: 0, visitors: 0 });
  const total = ordered.reduce((n, r) => n + r.visitors, 0);
  const pct = (n: number) => (total ? Math.round((n / total) * 100) : 0);
  const config: ChartConfiguration<"pie"> | null = total
    ? {
        type: "pie",
        data: {
          labels: ordered.map((r) => deviceLabel(r.label)),
          datasets: [
            {
              data: ordered.map((r) => r.visitors),
              backgroundColor: ordered.map((r) => deviceColors[r.label]),
              borderColor: "#ffffff",
              borderWidth: 2,
              hoverOffset: 6,
            },
          ],
        },
        options: {
          maintainAspectRatio: false,
          animation: false,
          layout: { padding: 6 },
          plugins: {
            legend: { display: false },
            tooltip: {
              callbacks: { label: (c) => ` ${formatNumber(ordered[c.dataIndex].visitors)} visitors (${pct(ordered[c.dataIndex].visitors)}%)` },
            },
          },
        },
      }
    : null;
  const canvas = useChart(config as ChartConfiguration | null, rows);
  if (!total) return <p className="empty-note">No visitors in this period yet.</p>;
  return (
    <div className="devices">
      <div className="chart-box devices-pie">
        <canvas ref={canvas} role="img" aria-label={ordered.map((r) => `${deviceLabel(r.label)} ${pct(r.visitors)}%`).join(", ")} />
      </div>
      <table className="devices-table">
        <thead>
          <tr>
            <th>Device</th>
            <th className="num">Visitors</th>
            <th className="num">Share</th>
          </tr>
        </thead>
        <tbody>
          {ordered.map((r) => (
            <tr key={r.label}>
              <td>
                <span className="vm-swatch" style={{ background: deviceColors[r.label] }} />
                {deviceLabel(r.label)}
              </td>
              <td className="num">{formatNumber(r.visitors)}</td>
              <td className="num">{pct(r.visitors)}%</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
