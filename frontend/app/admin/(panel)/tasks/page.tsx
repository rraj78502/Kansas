"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import Pager from "@/components/admin/Pager";
import { QuickAdd, TaskDetail, TaskRow, useTaskSummary } from "@/components/admin/tasks/Tasks";
import { adminApi, formatDay, type Paged, type Task } from "@/lib/admin";

export default function TasksPage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <Tasks />
    </Suspense>
  );
}

const views = [
  { key: "overdue", label: "Overdue" },
  { key: "today", label: "Today" },
  { key: "week", label: "Next 7 days" },
  { key: "later", label: "Later" },
  { key: "nodate", label: "No date" },
  { key: "done", label: "Done" },
];

function Tasks() {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const { user, refreshTasks } = useAdmin();
  const [summary, reloadSummary] = useTaskSummary();
  const view = params.get("view") ?? "";
  const who = params.get("who") ?? "me";
  const q = params.get("q") ?? "";
  const page = Number(params.get("page") ?? 1);
  const taskId = Number(params.get("task")) || null;
  const [list, setList] = useState<Paged<Task> | null>(null);
  const [error, setError] = useState("");

  const update = (patch: Record<string, string>) => {
    const p = new URLSearchParams(params.toString());
    for (const [k, v] of Object.entries({ page: "1", ...patch })) {
      if (v) p.set(k, v);
      else p.delete(k);
    }
    router.replace(`${pathname}?${p}`, { scroll: false });
  };

  const load = () => {
    const sp = new URLSearchParams({ assignee: who, q, page: String(page), pageSize: "50" });
    if (view === "done") sp.set("status", "done");
    else if (view) sp.set("when", view);
    return adminApi<Paged<Task>>(`/tasks?${sp}`)
      .then(setList)
      .catch((e) => setError(e.message));
  };
  useEffect(() => void load(), [view, who, q, page]);
  const changed = () => {
    void load();
    void reloadSummary();
    refreshTasks();
  };

  const c = summary?.counts;
  const counts: Record<string, number | undefined> = who === "me" ? { overdue: c?.overdue, today: c?.today, week: c?.week, nodate: c?.noDate } : {};

  // Group the open list by when it's due, so "All" reads like a planner.
  const today = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
  const groupOf = (t: Task) => (t.status !== "open" ? "" : !t.dueOn ? "No date" : t.dueOn < today ? "Overdue" : t.dueOn === today ? "Today" : "Coming up");
  const items = list?.items ?? [];
  const grouped: [string, Task[]][] = [];
  for (const t of items) {
    const g = view ? "" : groupOf(t);
    if (!grouped.length || grouped[grouped.length - 1][0] !== g) grouped.push([g, []]);
    grouped[grouped.length - 1][1].push(t);
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Tasks</h1>
          <p>Your to-dos, call-backs and reminders. Give a task to a colleague and they&apos;ll see it here.</p>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      {summary && (
        <section className="panel">
          <QuickAdd staff={summary.staff} me={user.id} onAdded={changed} />
        </section>
      )}

      <div className="tk-layout">
        <div>
          <div className="tk-tabs" role="tablist" aria-label="When">
            <button role="tab" aria-selected={view === ""} className={view === "" ? "on" : ""} onClick={() => update({ view: "" })}>
              All open
            </button>
            {views.map((v) => (
              <button key={v.key} role="tab" aria-selected={view === v.key} className={`${view === v.key ? "on" : ""}${v.key === "overdue" && counts.overdue ? " late" : ""}`} onClick={() => update({ view: v.key })}>
                {v.label}
                {counts[v.key] ? <span className="tk-n">{counts[v.key]}</span> : null}
              </button>
            ))}
          </div>
          <div className="toolbar">
            <input type="search" placeholder="Search tasks or students" defaultValue={q} onChange={(e) => update({ q: e.target.value })} aria-label="Search tasks" />
            <select aria-label="Whose tasks" value={who} onChange={(e) => update({ who: e.target.value })}>
              <option value="me">My tasks</option>
              <option value="none">Not assigned yet</option>
              {summary?.all && <option value="all">Everyone&apos;s</option>}
              {summary?.all &&
                summary.staff
                  .filter((s) => s.id !== user.id)
                  .map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
            </select>
          </div>
          <section className="panel">
            {!list ? (
              <div className="loading">Loading…</div>
            ) : items.length === 0 ? (
              <p className="muted tk-empty">{view === "done" ? "Nothing finished yet." : "Nothing here. Enjoy the calm."}</p>
            ) : (
              grouped.map(([g, ts]) => (
                <div key={g || "all"}>
                  {g && <h3 className={`tk-group${g === "Overdue" ? " tk-late" : ""}`}>{g}</h3>}
                  <ul className="tk-list">
                    {ts.map((t) => (
                      <TaskRow key={t.id} t={t} onOpen={(id) => update({ task: String(id), page: String(page) })} onChanged={changed} showAssignee={who !== "me"} />
                    ))}
                  </ul>
                </div>
              ))
            )}
          </section>
          {list && list.total > list.pageSize && <Pager page={list.page} pageSize={list.pageSize} total={list.total} onPage={(p) => update({ page: String(p) })} />}
        </div>

        <aside className="tk-side">
          {summary?.followUps && summary.followUps.length > 0 && (
            <section className="panel">
              <h2>Follow-ups due</h2>
              <p className="muted">From your interests.</p>
              <ul className="tk-fu">
                {summary.followUps.map((f) => (
                  <li key={f.interestId}>
                    {f.enquiryId ? <Link href={`/admin/enquiries/${f.enquiryId}`}>{f.personName}</Link> : f.personName}
                    <small className="sub">
                      {[f.service, f.country].filter(Boolean).join(" · ")} · <span className={f.overdue ? "tk-late" : ""}>{formatDay(f.nextFollowUp)}</span>
                    </small>
                  </li>
                ))}
              </ul>
              <Link href="/admin/interests?due=today&owner=me" className="link-btn">
                All follow-ups →
              </Link>
            </section>
          )}
          {summary?.team && summary.team.length > 0 && (
            <section className="panel">
              <h2>Team</h2>
              <table className="tk-team">
                <thead>
                  <tr>
                    <th>Who</th>
                    <th className="num">Open</th>
                    <th className="num">Late</th>
                    <th className="num">Done 7d</th>
                  </tr>
                </thead>
                <tbody>
                  {summary.team.map((t) => (
                    <tr key={t.userId ?? 0}>
                      <td>
                        <button className="link-btn" onClick={() => update({ who: t.userId ? String(t.userId) : "none", view: "" })}>
                          {t.userId === user.id ? "Me" : t.name}
                        </button>
                      </td>
                      <td className="num">{t.open}</td>
                      <td className={`num${t.overdue ? " tk-late" : ""}`}>{t.overdue}</td>
                      <td className="num">{t.done7}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>
          )}
        </aside>
      </div>

      {taskId && summary && <TaskDetail id={taskId} staff={summary.staff} onClose={() => update({ task: "", page: String(page) })} onChanged={changed} />}
    </>
  );
}
