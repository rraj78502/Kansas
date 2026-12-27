"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import DailyChart from "@/components/admin/DailyChart";
import HBars from "@/components/admin/HBars";
import Icon from "@/components/Icon";
import { useAdmin } from "@/components/admin/AdminShell";
import {
  AdminApiError,
  adminApi,
  amounts,
  downloadCSV,
  formatMoney,
  formatNumber,
  sourceLabel,
  stageLabel,
  type ReportHeadline,
  type ReportResponse,
  type WeeklyPreview,
} from "@/lib/admin";

export default function ReportsPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <Reports />
    </Suspense>
  );
}

const DAY = 86_400_000;
const iso = (d: Date) => d.toISOString().slice(0, 10);
const parse = (s: string) => new Date(`${s}T00:00:00Z`);
const addDays = (s: string, n: number) => iso(new Date(parse(s).getTime() + n * DAY));
/** Today in Nepal, as YYYY-MM-DD. */
const nepalToday = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
const dayFmt = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" });
const showDay = (s: string) => dayFmt.format(parse(s));
const span = (r: { from: string; to: string }) => Math.round((parse(r.to).getTime() - parse(r.from).getTime()) / DAY) + 1;

function presets(today: string) {
  const [y, m] = today.split("-").map(Number);
  const first = (yy: number, mm: number) => iso(new Date(Date.UTC(yy, mm - 1, 1)));
  const q = Math.floor((m - 1) / 3) * 3 + 1;
  return [
    { key: "7", label: "Last 7 days", from: addDays(today, -6), to: today },
    { key: "30", label: "Last 30 days", from: addDays(today, -29), to: today },
    { key: "month", label: "This month", from: first(y, m), to: today },
    { key: "last-month", label: "Last month", from: first(m === 1 ? y - 1 : y, m === 1 ? 12 : m - 1), to: addDays(first(y, m), -1) },
    { key: "quarter", label: "This quarter", from: first(y, q), to: today },
    { key: "year", label: "This year", from: first(y, 1), to: today },
  ];
}

const pct = (n: number, of: number) => (of > 0 ? `${Math.round((n / of) * 100)}%` : "—");

function Delta({ now, before, days }: { now: number; before: number; days: number }) {
  const d = now - before;
  const title = `${formatNumber(before)} in the ${days} days before`;
  if (d === 0) return <span className="tile-note" title={title}>Same as the {days} days before</span>;
  return (
    <span className={`tile-note rp-delta ${d > 0 ? "rp-up" : "rp-down"}`} title={title}>
      {d > 0 ? "+" : "−"}
      {formatNumber(Math.abs(d))} vs {formatNumber(before)} the {days} days before
    </span>
  );
}

function CsvButton({ name, rows }: { name: string; rows: () => (string | number)[][] }) {
  return (
    <button className="link-btn" onClick={() => downloadCSV(name, rows())}>
      <Icon name="download" size={15} /> CSV
    </button>
  );
}

function Reports() {
  const { user } = useAdmin();
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const today = nepalToday();
  const list = presets(today);
  const from = params.get("from") || addDays(today, -29);
  const to = params.get("to") || today;
  const [data, setData] = useState<ReportResponse | null>(null);
  const [error, setError] = useState("");
  const [custom, setCustom] = useState({ from, to });
  const [weekly, setWeekly] = useState(false);

  useEffect(() => {
    let live = true;
    setError("");
    adminApi<ReportResponse>(`/reports?from=${from}&to=${to}`)
      .then((r) => live && setData(r))
      .catch((e) => live && setError(e instanceof Error ? e.message : "Couldn't load the reports."));
    setCustom({ from, to });
    return () => {
      live = false;
    };
  }, [from, to]);

  const go = (f: string, t: string) => router.replace(`${pathname}?from=${f}&to=${t}`, { scroll: false });
  const active = list.find((p) => p.from === from && p.to === to)?.key ?? "custom";
  const rep = data?.report;
  const h = rep?.headline;
  const ph = data?.previousHeadline;
  const days = data ? span(data.range) : 0;
  const tag = data ? `${data.range.from}_to_${data.range.to}` : "";

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Business reports</h1>
          <p>
            {showDay(from)} to {showDay(to)}, Nepal time.
            {data && ` Compared with ${showDay(data.previous.from)} to ${showDay(data.previous.to)}.`}
          </p>
        </div>
        <button className="btn btn-light" onClick={() => setWeekly(true)}>
          <Icon name="mail" size={16} /> Weekly summary email
        </button>
      </div>

      <div className="rp-range">
        <div className="seg" role="radiogroup" aria-label="Date range">
          {list.map((p) => (
            <button key={p.key} role="radio" aria-checked={active === p.key} onClick={() => go(p.from, p.to)}>
              {p.label}
            </button>
          ))}
        </div>
        <form
          className="rp-custom"
          onSubmit={(e) => {
            e.preventDefault();
            if (custom.from && custom.to) go(custom.from, custom.to);
          }}
        >
          <input type="date" value={custom.from} max={today} onChange={(e) => setCustom({ ...custom, from: e.target.value })} aria-label="Start date" />
          <span aria-hidden="true">to</span>
          <input type="date" value={custom.to} onChange={(e) => setCustom({ ...custom, to: e.target.value })} aria-label="End date" />
          <button className="btn btn-light btn-sm" type="submit" aria-pressed={active === "custom"}>
            Show
          </button>
        </form>
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {!data && !error && <div className="loading">Loading…</div>}

      {data && rep && h && ph && (
        <>
          <div className={`tiles ${data.money ? "rp-tiles-5" : ""}`}>
            <div className="tile">
              <div className="tile-label">Leads</div>
              <div className="tile-value">{formatNumber(h.leads)}</div>
              <Delta now={h.leads} before={ph.leads} days={days} />
              <div className="tile-note">
                People who enquired ({formatNumber(h.enquiries)} {h.enquiries === 1 ? "enquiry" : "enquiries"})
              </div>
            </div>
            <div className="tile">
              <div className="tile-label">Applications started</div>
              <div className="tile-value">{formatNumber(h.applications)}</div>
              <Delta now={h.applications} before={ph.applications} days={days} />
            </div>
            <div className="tile">
              <div className="tile-label">Visas granted</div>
              <div className="tile-value">{formatNumber(h.visasGranted)}</div>
              <Delta now={h.visasGranted} before={ph.visasGranted} days={days} />
              <div className="tile-note">{formatNumber(h.visasRefused)} refused</div>
            </div>
            <div className="tile">
              <div className="tile-label">Students departed</div>
              <div className="tile-value">{formatNumber(h.departed)}</div>
              <Delta now={h.departed} before={ph.departed} days={days} />
            </div>
            {data.money && (
              <div className="tile">
                <div className="tile-label">Money received</div>
                <div className="tile-text">
                  {h.received?.length
                    ? h.received.map((a) => (
                        <div key={a.currency} className="rp-amount">
                          {formatMoney(a.currency, a.amount)}
                        </div>
                      ))
                    : "—"}
                </div>
                <div className="tile-note">Before: {amounts(ph.received)}</div>
              </div>
            )}
          </div>

          <div className="panel">
            <DailyChart
              data={rep.series}
              weekly={data.weekly}
              title={data.weekly ? "Enquiries per week" : "Enquiries per day"}
              note={`${showDay(data.range.from)} to ${showDay(data.range.to)}`}
            />
          </div>

          <div className="dash-grid rp-grid-even">
            <div className="panel">
              <div className="panel-head">
                <h2>Enquiries by source</h2>
              </div>
              <HBars data={rep.bySource} label={sourceLabel} />
            </div>
            <div className="panel">
              <div className="panel-head">
                <h2>Enquiries by country</h2>
              </div>
              <HBars data={rep.byCountry} label={(s) => s} />
            </div>
          </div>

          <div className="panel">
            <div className="panel-head">
              <div>
                <h2>Where good leads come from</h2>
                <span className="muted">People who enquired in this range, followed through to today.</span>
              </div>
              <CsvButton
                name={`lead-sources_${tag}.csv`}
                rows={() => [
                  ["Source", "People", "Started an application", "Visa granted"],
                  ...rep.sources.map((r) => [sourceLabel(r.source), r.leads, r.applied, r.granted]),
                ]}
              />
            </div>
            {rep.sources.length === 0 ? (
              <p className="muted">No enquiries in this range.</p>
            ) : (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>Source</th>
                      <th className="num">People</th>
                      <th className="num">Started an application</th>
                      <th className="num">Visa granted</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rep.sources.map((r) => (
                      <tr key={r.source}>
                        <td>{sourceLabel(r.source)}</td>
                        <td className="num">{formatNumber(r.leads)}</td>
                        <td className="num">
                          {formatNumber(r.applied)} <span className="muted">({pct(r.applied, r.leads)})</span>
                        </td>
                        <td className="num">
                          {formatNumber(r.granted)} <span className="muted">({pct(r.granted, r.leads)})</span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          <div className="panel">
            <div className="panel-head">
              <div>
                <h2>From enquiry to departure</h2>
                <span className="muted">How far the {formatNumber(rep.funnel.leads)} people who enquired in this range have got so far.</span>
              </div>
            </div>
            <ul className="hbars rp-funnel">
              {(
                [
                  ["Enquired", rep.funnel.leads],
                  ["Interest recorded", rep.funnel.interest],
                  ["Application started", rep.funnel.applied],
                  ["Offer received", rep.funnel.offer],
                  ["Visa lodged", rep.funnel.lodged],
                  ["Visa granted", rep.funnel.granted],
                  ["Departed", rep.funnel.departed],
                ] as [string, number][]
              ).map(([label, n]) => (
                <li key={label} className="hbar-row">
                  <div className="hbar-top">
                    <span>{label}</span>
                    <span>
                      {formatNumber(n)} <span className="muted">{pct(n, rep.funnel.leads)}</span>
                    </span>
                  </div>
                  <div className="hbar-track" aria-hidden="true">
                    <div className="hbar-fill" style={{ width: rep.funnel.leads ? `${(n / rep.funnel.leads) * 100}%` : 0 }} />
                  </div>
                </li>
              ))}
            </ul>
          </div>

          <div className="dash-grid rp-grid-even">
            <div className="panel">
              <div className="panel-head">
                <div>
                  <h2>Applications moved</h2>
                  <span className="muted">Applications that reached each stage in this range.</span>
                </div>
              </div>
              {rep.stagesReached.length === 0 ? (
                <p className="muted">No stage changes in this range.</p>
              ) : (
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>Stage</th>
                        <th className="num">Applications</th>
                      </tr>
                    </thead>
                    <tbody>
                      {rep.stagesReached.map((r) => (
                        <tr key={r.label}>
                          <td>{stageLabel(r.label)}</td>
                          <td className="num">{formatNumber(r.count)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
            <div className="panel">
              <div className="panel-head">
                <div>
                  <h2>Open applications today</h2>
                  <span className="muted">Not yet departed, refused or withdrawn.</span>
                </div>
              </div>
              {rep.pipeline.length === 0 ? (
                <p className="muted">No open applications.</p>
              ) : (
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>Stage</th>
                        <th className="num">Applications</th>
                      </tr>
                    </thead>
                    <tbody>
                      {rep.pipeline.map((r) => (
                        <tr key={r.label}>
                          <td>{stageLabel(r.label)}</td>
                          <td className="num">{formatNumber(r.count)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </div>

          <div className="panel">
            <div className="panel-head">
              <h2>Visa decisions</h2>
              <CsvButton
                name={`visa-decisions_${tag}.csv`}
                rows={() => [["Country", "Granted", "Refused"], ...rep.visaDecisions.map((r) => [r.country, r.granted, r.refused])]}
              />
            </div>
            {rep.visaDecisions.length === 0 ? (
              <p className="muted">No visa decisions recorded in this range.</p>
            ) : (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>Country</th>
                      <th className="num">Granted</th>
                      <th className="num">Refused</th>
                      <th className="num">Grant rate</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rep.visaDecisions.map((r) => (
                      <tr key={r.country}>
                        <td>{r.country}</td>
                        <td className="num">{formatNumber(r.granted)}</td>
                        <td className="num">{formatNumber(r.refused)}</td>
                        <td className="num">{pct(r.granted, r.granted + r.refused)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          <div className="panel">
            <div className="panel-head">
              <div>
                <h2>Team</h2>
                <span className="muted">What each person did in this range. Overdue tasks are as of today.</span>
              </div>
              <CsvButton
                name={`team_${tag}.csv`}
                rows={() => [
                  ["Staff", "New interests", "Applications started", "Stage moves", "Visas granted", "Tasks done", "Tasks overdue", "Visitors seen", "Messages sent"],
                  ...rep.team.map((r) => [r.name, r.interests, r.applications, r.stageMoves, r.visasGranted, r.tasksDone, r.tasksOverdue, r.visitorsSeen, r.messagesSent]),
                ]}
              />
            </div>
            {rep.team.length === 0 ? (
              <p className="muted">No recorded activity in this range.</p>
            ) : (
              <div className="table-wrap">
                <table className="rp-team">
                  <thead>
                    <tr>
                      <th>Staff</th>
                      <th className="num">New interests</th>
                      <th className="num">Applications started</th>
                      <th className="num">Stage moves</th>
                      <th className="num">Visas granted</th>
                      <th className="num">Tasks done</th>
                      <th className="num">Tasks overdue</th>
                      <th className="num">Visitors seen</th>
                      <th className="num">Messages sent</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rep.team.map((r) => (
                      <tr key={r.userId}>
                        <td>{r.name}</td>
                        <td className="num">{r.interests}</td>
                        <td className="num">{r.applications}</td>
                        <td className="num">{r.stageMoves}</td>
                        <td className="num">{r.visasGranted}</td>
                        <td className="num">{r.tasksDone}</td>
                        <td className={`num ${r.tasksOverdue ? "rp-late" : ""}`}>{r.tasksOverdue}</td>
                        <td className="num">{r.visitorsSeen}</td>
                        <td className="num">{r.messagesSent}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          {rep.money && (
            <div className="panel">
              <div className="panel-head">
                <div>
                  <h2>Money</h2>
                  <span className="muted">Each currency is shown separately; nothing is converted.</span>
                </div>
              </div>
              <div className="table-wrap">
                <table>
                  <tbody>
                    <tr>
                      <th scope="row">Invoiced in this range</th>
                      <td>{amounts(rep.money.invoiced)}</td>
                    </tr>
                    <tr>
                      <th scope="row">Received in this range</th>
                      <td>{amounts(rep.money.received)}</td>
                    </tr>
                    <tr>
                      <th scope="row">Still to be paid today</th>
                      <td>{amounts(rep.money.outstanding)}</td>
                    </tr>
                    <tr>
                      <th scope="row">Overdue today</th>
                      <td>
                        {amounts(rep.money.overdue)}
                        {rep.money.overdueCount > 0 && (
                          <span className="muted">
                            {" "}
                            ({rep.money.overdueCount} {rep.money.overdueCount === 1 ? "invoice" : "invoices"})
                          </span>
                        )}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          )}
          {!data.money && user && <p className="panel-foot">Money figures are shown to staff who can also manage invoices.</p>}
        </>
      )}

      {weekly && <WeeklyDialog onClose={() => setWeekly(false)} />}
    </>
  );
}

function WeeklyDialog({ onClose }: { onClose: () => void }) {
  const [p, setP] = useState<WeeklyPreview | null>(null);
  const [error, setError] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    adminApi<WeeklyPreview>("/reports/weekly")
      .then(setP)
      .catch((e) => setError(e instanceof Error ? e.message : "Couldn't load the preview."));
  }, []);
  useEffect(() => {
    const esc = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, [onClose]);

  const toggle = async (on: boolean) => {
    setError("");
    setNote("");
    setP((x) => (x ? { ...x, on } : x));
    try {
      await adminApi("/auth/weekly-summary", { method: "PUT", body: { on } });
      setNote(on ? "You'll get this every Sunday morning." : "You won't get the weekly summary.");
    } catch (e) {
      setP((x) => (x ? { ...x, on: !on } : x));
      setError(e instanceof Error ? e.message : "Couldn't save.");
    }
  };
  const send = async () => {
    setBusy(true);
    setError("");
    try {
      const r = await adminApi<{ sentTo: string }>("/reports/weekly/send", { method: "POST", body: {} });
      setNote(`Sent to ${r.sentTo}.`);
    } catch (e) {
      setError(e instanceof AdminApiError || e instanceof Error ? e.message : "Couldn't send.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal modal-wide" role="dialog" aria-modal="true" aria-labelledby="wk-title" onClick={(e) => e.stopPropagation()}>
        <h2 id="wk-title">Weekly summary email</h2>
        <p className="muted">
          Sent every Sunday morning to staff who can see reports, covering Sunday to Saturday of the week before. It has counts only, no student
          names.
        </p>
        {error && <div className="alert alert-error">{error}</div>}
        {note && <div className="alert alert-ok">{note}</div>}
        {!p && !error && <div className="loading">Loading…</div>}
        {p && (
          <>
            {!p.emailReady && <div className="alert alert-warn">Email isn&apos;t set up on the server yet, so nothing will be sent until it is.</div>}
            <div className="rp-mail">
              <div className="rp-mail-subject">{p.subject}</div>
              <pre>{p.body}</pre>
            </div>
            <label className="rp-check">
              <input type="checkbox" checked={p.on} onChange={(e) => toggle(e.target.checked)} /> Send me this every Sunday
            </label>
          </>
        )}
        <div className="vp-actions">
          <button className="btn btn-light" onClick={onClose}>
            Close
          </button>
          <button className="btn btn-primary" onClick={send} disabled={!p?.emailReady || busy}>
            {busy ? "Sending…" : "Email it to me now"}
          </button>
        </div>
      </div>
    </div>
  );
}
