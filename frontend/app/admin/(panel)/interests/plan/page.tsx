"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import HBars from "@/components/admin/HBars";
import Icon from "@/components/Icon";
import { useAdmin } from "@/components/admin/AdminShell";
import {
  adminApi,
  can,
  formatMonth,
  formatNpr,
  formatNumber,
  interestStatuses,
  interestStatusLabel,
  stageLabel,
  type InterestStats,
  type QuoteStats,
} from "@/lib/admin";

/** "Plan ahead": how many people want which intake, country and service, and why leads are lost. */
export default function PlanAheadPage() {
  const { user } = useAdmin();
  const [stats, setStats] = useState<InterestStats | null>(null);
  const [quotes, setQuotes] = useState<QuoteStats | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    adminApi<InterestStats>("/interests/stats")
      .then(setStats)
      .catch((e) => setError(e.message));
    if (can(user, "quotations.manage"))
      adminApi<QuoteStats>("/quotations/stats")
        .then(setQuotes)
        .catch(() => {});
  }, [user]);

  const back = (
    <Link href="/admin/interests" className="back-link">
      <Icon name="arrowLeft" size={16} /> Interests
    </Link>
  );
  if (error)
    return (
      <>
        {back}
        <div className="alert alert-error">{error}</div>
      </>
    );
  if (!stats) return <div className="loading">Loading…</div>;

  const maxIntake = Math.max(1, ...stats.byIntake.map((m) => m.count));
  const pipeline = interestStatuses
    .map((s) => ({ label: s.value, count: stats.byStatus.find((b) => b.label === s.value)?.count ?? 0 }))
    .filter((s) => s.count > 0);

  return (
    <>
      {back}
      <div className="admin-head">
        <div>
          <h1>Plan ahead</h1>
          <p>Use this to plan seminars, university visits and staffing. Counts are interests that are open or already converted.</p>
        </div>
      </div>

      <div className="tiles">
        <div className="tile">
          <div className="tile-label">Open interests</div>
          <div className="tile-value">{formatNumber(stats.openInterests)}</div>
          <Link href="/admin/interests">View list →</Link>
        </div>
        <div className="tile">
          <div className="tile-label">Follow-ups due today</div>
          <div className="tile-value">{formatNumber(stats.dueToday)}</div>
          <Link href="/admin/interests?due=today">See them →</Link>
        </div>
        <div className="tile">
          <div className="tile-label">Overdue follow-ups</div>
          <div className="tile-value">{formatNumber(stats.overdue)}</div>
          <Link href="/admin/interests?due=today">Catch up →</Link>
        </div>
        <div className="tile">
          <div className="tile-label">Drafts to check</div>
          <div className="tile-value">{formatNumber(stats.drafts)}</div>
          <Link href="/admin/interests?drafts=1">Check them →</Link>
        </div>
      </div>

      <section className="panel">
        <h2>By intake, next 12 months</h2>
        <p className="panel-desc">How many people want to start in each month. Select a month to see who.</p>
        <div className="in-months" role="list">
          {stats.byIntake.map((m) => (
            <Link
              key={m.label}
              role="listitem"
              href={`/admin/interests?status=&intake=${m.label}`}
              className="in-month"
              aria-label={`${formatMonth(m.label)}: ${m.count}`}
              title={`${formatMonth(m.label)}: ${m.count}`}
            >
              <span className="in-month-count">{m.count || ""}</span>
              <span className="in-month-bar" style={{ height: `${Math.max(2, (m.count / maxIntake) * 100)}%` }} />
              <span className="in-month-label">{formatMonth(m.label).replace(" 20", " ’")}</span>
            </Link>
          ))}
        </div>
      </section>

      <div className="dash-grid">
        <section className="panel">
          <h2>By country (open)</h2>
          {stats.byCountry.length ? <HBars data={stats.byCountry} label={(s) => s} /> : <p className="muted">No open interests yet.</p>}
        </section>
        <section className="panel">
          <h2>Pipeline</h2>
          {pipeline.length ? <HBars data={pipeline} label={interestStatusLabel} /> : <p className="muted">No interests yet.</p>}
        </section>
        <section className="panel">
          <h2>Why leads are lost</h2>
          {stats.dropReasons.length ? <HBars data={stats.dropReasons} label={(s) => s} /> : <p className="muted">Nothing dropped yet.</p>}
        </section>
        {can(user, "applications.manage") && (
          <section className="panel">
            <h2>Applications by stage</h2>
            {stats.byStage.length ? <HBars data={stats.byStage} label={stageLabel} /> : <p className="muted">No applications yet.</p>}
          </section>
        )}
      </div>

      <section className="panel">
        <h2>Conversion by service</h2>
        {stats.byService.length === 0 ? (
          <p className="muted">No interests yet.</p>
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Service</th>
                  <th>Interests</th>
                  <th>Converted</th>
                  <th>Dropped</th>
                  <th>Conversion rate</th>
                </tr>
              </thead>
              <tbody>
                {stats.byService.map((s) => (
                  <tr key={s.service}>
                    <td>{s.service}</td>
                    <td>{formatNumber(s.total)}</td>
                    <td>{formatNumber(s.converted)}</td>
                    <td>{formatNumber(s.dropped)}</td>
                    <td>{s.total ? `${Math.round((s.converted / s.total) * 100)}%` : "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {quotes && (
        <section className="panel">
          <h2>Quotes</h2>
          <p className="muted">
            Average quote in the last 90 days: <strong>{quotes.averageNpr ? formatNpr(quotes.averageNpr) : "—"}</strong>
            {quotes.sentWithBudget > 0 && (
              <>
                {" "}
                · {formatNumber(quotes.overBudget)} of {formatNumber(quotes.sentWithBudget)} quotes with a known budget were over it
              </>
            )}
          </p>
          {quotes.byService.length === 0 ? (
            <p className="muted">No quotes sent in the last 12 months.</p>
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Service</th>
                    <th>Quotes sent</th>
                    <th>Accepted</th>
                    <th>Acceptance rate</th>
                    <th>Average total</th>
                  </tr>
                </thead>
                <tbody>
                  {quotes.byService.map((s) => (
                    <tr key={s.service}>
                      <td>{s.service}</td>
                      <td>{formatNumber(s.sent)}</td>
                      <td>{formatNumber(s.accepted)}</td>
                      <td>{s.sent ? `${Math.round((s.accepted / s.sent) * 100)}%` : "—"}</td>
                      <td>{formatNpr(s.average)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}
    </>
  );
}
