"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import DailyChart from "@/components/admin/DailyChart";
import HBars from "@/components/admin/HBars";
import StatusBadge from "@/components/admin/StatusBadge";
import Icon from "@/components/Icon";
import { groups, useAdmin } from "@/components/admin/AdminShell";
import {
  adminApi,
  can,
  formatDateTime,
  formatNumber,
  sourceLabel,
  statusLabel,
  statuses,
  type Enquiry,
  type InterestStats,
  type QuoteStats,
  type Paged,
  type Stats,
} from "@/lib/admin";

export default function DashboardPage() {
  const { user } = useAdmin();
  if (!can(user, "enquiries.manage")) return <RoleHome />;
  return <EnquiryDashboard />;
}

/** The start page for roles that don't handle enquiries: shortcuts to what they can use. */
function RoleHome() {
  const { user } = useAdmin();
  const links = groups.flatMap((g) => g.links).filter((l) => l.href !== "/admin" && l.href !== "/admin/account" && can(user, l.perm));
  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Welcome back, {user.name.split(" ")[0]}</h1>
          <p>
            You&apos;re signed in as <strong>{user.role}</strong>. These are the parts of the panel your role can use.
          </p>
        </div>
      </div>
      <div className="role-home">
        {links.map((l) => (
          <Link key={l.href} href={l.href} className="panel role-home-card">
            <Icon name={l.icon} size={22} />
            <strong>{l.label}</strong>
          </Link>
        ))}
        {!links.length && <p className="muted">Your role has no sections yet. Ask an admin to give it permissions.</p>}
      </div>
    </>
  );
}

function EnquiryDashboard() {
  const { user } = useAdmin();
  const [stats, setStats] = useState<Stats | null>(null);
  const [recent, setRecent] = useState<Enquiry[]>([]);
  const [error, setError] = useState("");
  const [follow, setFollow] = useState<InterestStats | null>(null);
  const [quotes, setQuotes] = useState<QuoteStats | null>(null);
  const [docs, setDocs] = useState<{ all: number; mine: number } | null>(null);
  const [tasks, setTasks] = useState<{ overdue: number; today: number; week: number } | null>(null);
  const [visa, setVisa] = useState<{ today: number; requests: number; late: number; refused: number; full: boolean } | null>(null);

  useEffect(() => {
    Promise.all([adminApi<Stats>("/stats"), adminApi<Paged<Enquiry>>("/enquiries?pageSize=6")])
      .then(([s, r]) => {
        setStats(s);
        setRecent(r.items);
      })
      .catch((e) => setError(e.message));
    adminApi<InterestStats>("/interests/stats")
      .then(setFollow)
      .catch(() => {});
    if (can(user, "documents.view"))
      Promise.all([adminApi<{ toReview: number }>("/documents/review-count"), adminApi<{ toReview: number }>("/documents/review-count?owner=me")])
        .then(([a, m]) => setDocs({ all: a.toReview, mine: m.toReview }))
        .catch(() => {});
    if (can(user, "visas.view|visas.manage"))
      adminApi<{ week: { appointments: { startsAt: string }[]; requests: { dueOn: string }[]; refused: unknown[] }; full: boolean }>("/visa/week?days=1")
        .then((d) => {
          const t = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
          setVisa({
            today: d.week.appointments.length,
            requests: d.week.requests.length,
            late: d.week.requests.filter((r) => r.dueOn < t).length,
            refused: d.week.refused.length,
            full: d.full,
          });
        })
        .catch(() => {});
    if (can(user, "tasks.use|tasks.all"))
      adminApi<{ counts: { overdue: number; today: number; week: number } }>("/tasks/summary")
        .then((d) => setTasks(d.counts))
        .catch(() => {});
    if (can(user, "quotations.manage"))
      adminApi<QuoteStats>("/quotations/stats")
        .then(setQuotes)
        .catch(() => {});
  }, [user]);

  if (error) return <div className="alert alert-error">{error}</div>;
  if (!stats) return <div className="loading">Loading dashboard…</div>;

  const diff = stats.enquiriesLast7Days - stats.enquiriesPrevious7Days;
  const byStatus = statuses
    .map((s) => ({ label: s.value, count: stats.byStatus.find((b) => b.label === s.value)?.count ?? 0 }))
    .filter((s) => s.count > 0);

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Welcome back, {user.name.split(" ")[0]}</h1>
          <p>Here&apos;s what&apos;s happening with enquiries from the website.</p>
        </div>
      </div>

      <div className="tiles">
        <div className="tile">
          <div className="tile-label">New enquiries</div>
          <div className="tile-value">{formatNumber(stats.newEnquiries)}</div>
          <Link href="/admin/enquiries?status=new">Review now →</Link>
        </div>
        <div className="tile">
          <div className="tile-label">Last 7 days</div>
          <div className="tile-value">{formatNumber(stats.enquiriesLast7Days)}</div>
          <div className="tile-note">
            {diff === 0 ? "Same as" : `${formatNumber(Math.abs(diff))} ${diff > 0 ? "more than" : "fewer than"}`} the
            previous 7 days
          </div>
        </div>
        <div className="tile">
          <div className="tile-label">All enquiries</div>
          <div className="tile-value">{formatNumber(stats.totalEnquiries)}</div>
          <Link href="/admin/enquiries">View all →</Link>
        </div>
        <div className="tile">
          <div className="tile-label">Newsletter subscribers</div>
          <div className="tile-value">{formatNumber(stats.totalSubscribers)}</div>
          <Link href="/admin/subscribers">View list →</Link>
        </div>
      </div>

      {tasks && (
        <section className="panel dash-follow" aria-labelledby="tasks-title">
          <div className="panel-head">
            <h2 id="tasks-title">Your tasks</h2>
            <Link href="/admin/tasks" className="link-btn">
              Open tasks
            </Link>
          </div>
          <div className="follow-row">
            <Link href="/admin/tasks?view=overdue" className={tasks.overdue ? "follow-item follow-late" : "follow-item"}>
              <strong>{formatNumber(tasks.overdue)}</strong> overdue
            </Link>
            <Link href="/admin/tasks?view=today" className={tasks.today ? "follow-item follow-hot" : "follow-item"}>
              <strong>{formatNumber(tasks.today)}</strong> due today
            </Link>
            <Link href="/admin/tasks?view=week" className="follow-item">
              <strong>{formatNumber(tasks.week)}</strong> in the next 7 days
            </Link>
          </div>
        </section>
      )}

      {follow && (
        <section className="panel dash-follow" aria-labelledby="follow-title">
          <div className="panel-head">
            <h2 id="follow-title">Your follow-ups</h2>
            <Link href="/admin/interests/plan" className="link-btn">
              Plan ahead
            </Link>
          </div>
          <div className="follow-row">
            <Link href="/admin/interests?due=today&owner=me" className={follow.myDueToday ? "follow-item follow-hot" : "follow-item"}>
              <strong>{formatNumber(follow.myDueToday)}</strong> due today
            </Link>
            <Link href="/admin/interests?due=today&owner=me" className={follow.myOverdue ? "follow-item follow-late" : "follow-item"}>
              <strong>{formatNumber(follow.myOverdue)}</strong> overdue
            </Link>
            <Link href="/admin/interests?drafts=1" className="follow-item">
              <strong>{formatNumber(follow.drafts)}</strong> drafts to check
            </Link>
            <Link href="/admin/interests" className="follow-item">
              <strong>{formatNumber(follow.openInterests)}</strong> open interests
            </Link>
            <span className="muted follow-team">
              Whole team: {formatNumber(follow.dueToday)} due today, {formatNumber(follow.overdue)} overdue
            </span>
          </div>
        </section>
      )}

      {visa && (visa.today > 0 || visa.requests > 0 || visa.refused > 0) && (
        <section className="panel dash-follow" aria-labelledby="visa-title">
          <div className="panel-head">
            <h2 id="visa-title">Visa</h2>
            <Link href="/admin/visa" className="link-btn">
              This week
            </Link>
          </div>
          <div className="follow-row">
            <Link href="/admin/visa" className={visa.today ? "follow-item follow-hot" : "follow-item"}>
              <strong>{formatNumber(visa.today)}</strong> appointments today
            </Link>
            {visa.full && (
              <Link href="/admin/visa" className={visa.late ? "follow-item follow-late" : "follow-item"}>
                <strong>{formatNumber(visa.requests)}</strong> visa office requests due by tomorrow
                {visa.late > 0 && <span className="sub"> ({formatNumber(visa.late)} overdue)</span>}
              </Link>
            )}
            {visa.full && visa.refused > 0 && (
              <Link href="/admin/visa" className="follow-item follow-late">
                <strong>{formatNumber(visa.refused)}</strong> refusals to follow up
              </Link>
            )}
          </div>
        </section>
      )}

      {docs && docs.all > 0 && (
        <section className="panel dash-follow" aria-labelledby="docs-title">
          <div className="panel-head">
            <h2 id="docs-title">Documents to review</h2>
          </div>
          <div className="follow-row">
            <Link href="/admin/applications?view=list&stage=&docs=review" className="follow-item follow-hot">
              <strong>{formatNumber(docs.all)}</strong> uploaded, waiting for review
              {docs.mine > 0 && <span className="sub"> ({formatNumber(docs.mine)} on your applications)</span>}
            </Link>
          </div>
        </section>
      )}

      {quotes && (
        <section className="panel dash-follow" aria-labelledby="quotes-title">
          <div className="panel-head">
            <h2 id="quotes-title">Quotes</h2>
            <Link href="/admin/quotations" className="link-btn">
              All quotes
            </Link>
          </div>
          <div className="follow-row">
            <Link href="/admin/quotations?view=replies" className={quotes.replies ? "follow-item follow-hot" : "follow-item"}>
              <strong>{formatNumber(quotes.replies)}</strong> replies waiting
              {quotes.myReplies > 0 && <span className="sub"> ({formatNumber(quotes.myReplies)} yours)</span>}
            </Link>
            <Link href="/admin/quotations?view=expiring" className={quotes.expiring ? "follow-item follow-late" : "follow-item"}>
              <strong>{formatNumber(quotes.expiring)}</strong> expiring this week
            </Link>
            <Link href="/admin/quotations?view=drafts" className="follow-item">
              <strong>{formatNumber(quotes.drafts)}</strong> of your drafts
            </Link>
            <span className="muted follow-team">
              Last 30 days: {formatNumber(quotes.sent30)} sent, {formatNumber(quotes.accepted30)} accepted
            </span>
          </div>
        </section>
      )}

      <div className="dash-grid">
        <section className="panel">
          <DailyChart data={stats.daily} />
        </section>
        <section className="panel">
          <h2>By status</h2>
          <HBars data={byStatus} label={statusLabel} />
        </section>
        <section className="panel">
          <div className="panel-head">
            <h2>Latest enquiries</h2>
            <Link href="/admin/enquiries" className="link-btn">
              View all
            </Link>
          </div>
          {recent.length === 0 ? (
            <p className="muted">No enquiries yet. They&apos;ll appear here as soon as someone fills in a form on the website.</p>
          ) : (
            <div className="table-wrap">
              <table>
                <tbody>
                  {recent.map((e) => (
                    <tr key={e.id} className="clickable" onClick={() => (window.location.href = `/admin/enquiries/${e.id}`)}>
                      <td>
                        <Link href={`/admin/enquiries/${e.id}`}>
                          <strong>{e.name || e.email}</strong>
                        </Link>
                        <span className="sub">{[e.country, e.course || e.visaType].filter(Boolean).join(" · ") || sourceLabel(e.source)}</span>
                      </td>
                      <td>
                        <StatusBadge status={e.status} />
                      </td>
                      <td className="muted" style={{ whiteSpace: "nowrap" }}>
                        {formatDateTime(e.createdAt)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
        <div style={{ display: "grid", gap: "1.25rem", alignContent: "start" }}>
          <section className="panel">
            <h2>Top countries</h2>
            <HBars data={stats.byCountry} label={(s) => s} />
          </section>
          <section className="panel">
            <h2>By form</h2>
            <HBars data={stats.bySource} label={sourceLabel} />
          </section>
          {stats.byCampaign?.length > 0 && (
            <section className="panel">
              <h2>Where leads came from</h2>
              <HBars data={stats.byCampaign} label={(s) => s} />
            </section>
          )}
          {stats.byForm?.length > 0 && (
            <section className="panel">
              <h2>Lead forms</h2>
              <HBars data={stats.byForm} label={(s) => s} />
            </section>
          )}
        </div>
      </div>
    </>
  );
}
