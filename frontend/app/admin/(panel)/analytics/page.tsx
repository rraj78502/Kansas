"use client";

import dynamic from "next/dynamic";
import { useCallback, useEffect, useState } from "react";
import { DevicesChart, PagesChart } from "@/components/admin/AnalyticsCharts";
import {
  adminApi,
  countryName,
  formatDateTime,
  formatNumber,
  periods,
  type AnalyticsOverview,
  type CountRow,
  type LocationRow,
  type MapPoint,
  type Period,
  type Realtime,
} from "@/lib/admin";

const VisitorMap = dynamic(() => import("@/components/admin/VisitorMap"), {
  ssr: false,
  loading: () => <div className="vm-map vm-loading">Loading map…</div>,
});

const REFRESH_MS = 30_000;

type PeriodData = { locations: LocationRow[]; map: MapPoint[]; pages: CountRow[]; devices: CountRow[]; referrers: CountRow[] };
type Items<T> = { items: T[] };

const plural = (n: number, word: string) => `${formatNumber(n)} ${word}${n === 1 ? "" : "s"}`;

export default function AnalyticsPage() {
  const [overview, setOverview] = useState<AnalyticsOverview | null>(null);
  const [realtime, setRealtime] = useState<Realtime | null>(null);
  const [period, setPeriod] = useState<Period>("week");
  const [data, setData] = useState<PeriodData | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [sort, setSort] = useState<{ key: "visitors" | "lastVisit"; desc: boolean }>({ key: "visitors", desc: true });

  // Headline numbers and "online now", refreshed every 30 seconds while the tab is open.
  const refresh = useCallback(() => {
    Promise.all([adminApi<AnalyticsOverview>("/analytics/overview"), adminApi<Realtime>("/analytics/realtime")])
      .then(([o, r]) => {
        setOverview(o);
        setRealtime(r);
      })
      .catch((e) => setError(e.message));
  }, []);
  useEffect(() => {
    refresh();
    const t = setInterval(() => document.visibilityState === "visible" && refresh(), REFRESH_MS);
    const onShow = () => document.visibilityState === "visible" && refresh();
    document.addEventListener("visibilitychange", onShow);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", onShow);
    };
  }, [refresh]);

  useEffect(() => {
    let stale = false;
    setLoading(true);
    const q = `?period=${period}`;
    Promise.all([
      adminApi<Items<LocationRow>>(`/analytics/visitors${q}`),
      adminApi<Items<MapPoint>>(`/analytics/map${q}`),
      adminApi<Items<CountRow>>(`/analytics/pages${q}`),
      adminApi<Items<CountRow>>(`/analytics/devices${q}`),
      adminApi<Items<CountRow>>(`/analytics/referrers${q}`),
    ])
      .then(([l, m, p, d, r]) => {
        if (stale) return;
        setData({ locations: l.items, map: m.items, pages: p.items, devices: d.items, referrers: r.items });
        setError("");
      })
      .catch((e) => !stale && setError(e.message))
      .finally(() => !stale && setLoading(false));
    return () => {
      stale = true;
    };
  }, [period]);

  const o = overview?.overview;
  const periodLabel = periods.find((p) => p.value === period)!.label.toLowerCase();
  const locations = [...(data?.locations ?? [])].sort((a, b) => {
    const d = sort.key === "visitors" ? a.visitors - b.visitors || a.visits - b.visits : Date.parse(a.lastVisit) - Date.parse(b.lastVisit);
    return sort.desc ? -d : d;
  });
  const sortBy = (key: "visitors" | "lastVisit") => setSort((s) => ({ key, desc: s.key === key ? !s.desc : true }));
  const ariaSort = (key: "visitors" | "lastVisit") => (sort.key === key ? (sort.desc ? "descending" : "ascending") : "none");
  const arrow = (key: "visitors" | "lastVisit") => (sort.key === key ? (sort.desc ? " ↓" : " ↑") : "");
  const referrerTotal = (data?.referrers ?? []).reduce((n, r) => n + r.visitors, 0);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Visitor analytics</h1>
          <p>Website visitors who accepted cookies. Logs are kept for 90 days.</p>
        </div>
        <div className="online-pill" aria-live="polite">
          <span className="online-dot" aria-hidden="true" />
          {realtime ? `${plural(realtime.online, "visitor")} online now` : "Checking who's online…"}
        </div>
      </div>

      {error && <div className="alert alert-error">{error}</div>}

      <div className="tiles">
        {(
          [
            ["Visits today", o?.today],
            ["Last 7 days", o?.week],
            ["Last 30 days", o?.month],
            ["All time", o?.all],
          ] as const
        ).map(([label, c]) => (
          <div className="tile" key={label}>
            <div className="tile-label">{label}</div>
            <div className="tile-value">{c ? formatNumber(c.visits) : "–"}</div>
            <div className="tile-note">{c ? `${plural(c.visitors, "unique visitor")}` : " "}</div>
          </div>
        ))}
      </div>
      <div className="tiles">
        <div className="tile">
          <div className="tile-label">Unique visitors today</div>
          <div className="tile-value">{o ? formatNumber(o.today.visitors) : "–"}</div>
          <div className="tile-note">Counted once each, however many pages they see</div>
        </div>
        <div className="tile">
          <div className="tile-label">Online now</div>
          <div className="tile-value">{realtime ? formatNumber(realtime.online) : "–"}</div>
          <div className="tile-note">Active in the last {realtime?.windowMinutes ?? 5} minutes · updates every 30s</div>
        </div>
        <div className="tile">
          <div className="tile-label">Most visited page today</div>
          <div className="tile-text">{o?.topPage.label || "–"}</div>
          <div className="tile-note">{o?.topPage.label ? plural(o.topPage.visits, "visit") : "No visits yet today"}</div>
        </div>
        <div className="tile">
          <div className="tile-label">Top referrer today</div>
          <div className="tile-text">{o?.topReferrer.label || "–"}</div>
          <div className="tile-note">{o?.topReferrer.label ? plural(o.topReferrer.visitors, "visitor") : "No referred visits yet today"}</div>
        </div>
      </div>

      <div className="seg-row">
        <div className="seg" role="group" aria-label="Period">
          {periods.map((p) => (
            <button key={p.value} type="button" aria-pressed={period === p.value} onClick={() => setPeriod(p.value)}>
              {p.label}
            </button>
          ))}
        </div>
        {loading && <span className="seg-status">Loading…</span>}
      </div>

      <section className="panel">
        <div className="panel-head">
          <h2>Visitor map</h2>
          <span className="panel-meta">{data ? plural(data.map.length, "place") : ""}</span>
        </div>
        <VisitorMap points={data?.map ?? []} />
        <p className="panel-foot">New visitors appear on the map once their city is looked up, within about 5 minutes.</p>
      </section>

      <div className="dash-grid an-grid">
        <section className="panel">
          <div className="panel-head">
            <h2>Top pages</h2>
            <span className="panel-meta">Visits, {periodLabel}</span>
          </div>
          {data && <PagesChart rows={data.pages} />}
        </section>
        <section className="panel">
          <div className="panel-head">
            <h2>Devices</h2>
            <span className="panel-meta">Visitors, {periodLabel}</span>
          </div>
          {data && <DevicesChart rows={data.devices} />}
        </section>
      </div>

      <div className="dash-grid an-grid">
        <section className="panel panel-flush">
          <div className="panel-head">
            <h2>Locations</h2>
            <span className="panel-meta">{periods.find((p) => p.value === period)!.label}</span>
          </div>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>Country</th>
                  <th>City</th>
                  <th className="num" aria-sort={ariaSort("visitors")}>
                    <button type="button" className="th-sort" onClick={() => sortBy("visitors")}>
                      Visitors{arrow("visitors")}
                    </button>
                  </th>
                  <th aria-sort={ariaSort("lastVisit")}>
                    <button type="button" className="th-sort" onClick={() => sortBy("lastVisit")}>
                      Last visited{arrow("lastVisit")}
                    </button>
                  </th>
                </tr>
              </thead>
              <tbody>
                {locations.map((l) => (
                  <tr key={`${l.country}|${l.city}`}>
                    <td>{countryName(l.country) || <span className="muted">Unknown</span>}</td>
                    <td>{l.city || <span className="muted">Not known yet</span>}</td>
                    <td className="num">
                      {formatNumber(l.visitors)}
                      <span className="sub">{plural(l.visits, "visit")}</span>
                    </td>
                    <td>{formatDateTime(l.lastVisit)}</td>
                  </tr>
                ))}
                {data && !locations.length && (
                  <tr>
                    <td colSpan={4} className="empty-cell">
                      No visitors in this period yet.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>

        <section className="panel panel-flush">
          <div className="panel-head">
            <h2>Traffic sources</h2>
            <span className="panel-meta">Where visits started</span>
          </div>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>Source</th>
                  <th className="num">Visitors</th>
                  <th className="num">Share</th>
                </tr>
              </thead>
              <tbody>
                {(data?.referrers ?? []).map((r) => (
                  <tr key={r.label || "direct"}>
                    <td>{r.label || <span className="muted">Direct or bookmark</span>}</td>
                    <td className="num">
                      {formatNumber(r.visitors)}
                      <span className="sub">{plural(r.visits, "visit")}</span>
                    </td>
                    <td className="num">{referrerTotal ? Math.round((r.visitors / referrerTotal) * 100) : 0}%</td>
                  </tr>
                ))}
                {data && !data.referrers.length && (
                  <tr>
                    <td colSpan={3} className="empty-cell">
                      No visits in this period yet.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
      </div>

      <section className="panel">
        <div className="panel-head">
          <h2>Right now</h2>
          <span className="panel-meta">Pages open in the last {realtime?.windowMinutes ?? 5} minutes</span>
        </div>
        {realtime && realtime.pages.length ? (
          <ul className="live-list">
            {realtime.pages.map((p) => (
              <li key={p.label}>
                <span>{p.label}</span>
                <strong>{plural(p.visitors, "visitor")}</strong>
              </li>
            ))}
          </ul>
        ) : (
          <p className="empty-note">Nobody is on the site right now.</p>
        )}
      </section>
    </>
  );
}
