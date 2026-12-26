"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { HistoryList } from "@/components/admin/interests/InterestsPanel";
import {
  AdminApiError,
  adminApi,
  can,
  formatDay,
  taskKindLabels,
  taskRepeatLabels,
  type HistoryEvent,
  type Paged,
  type Task,
  type TaskStaff,
  type TaskSummary,
} from "@/lib/admin";

export const nepalToday = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
const plusDays = (n: number) => {
  const d = new Date(`${nepalToday()}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
};

/** "Today", "Tomorrow", "Yesterday" or the date, plus the time. */
export function dueLabel(t: Pick<Task, "dueOn" | "dueTime">) {
  if (!t.dueOn) return "";
  const map: Record<string, string> = { [nepalToday()]: "Today", [plusDays(1)]: "Tomorrow", [plusDays(-1)]: "Yesterday" };
  return `${map[t.dueOn] ?? formatDay(t.dueOn)}${t.dueTime ? ` ${t.dueTime}` : ""}`;
}

export function useTaskSummary() {
  const [s, setS] = useState<TaskSummary | null>(null);
  const load = () =>
    adminApi<TaskSummary>("/tasks/summary")
      .then(setS)
      .catch(() => {});
  useEffect(() => void load(), []);
  return [s, load] as const;
}

type Link_ = { enquiryId?: number; applicationId?: number };

/** One line to add a task: title, who, when; more options on demand. */
export function QuickAdd({ staff, me, link, onAdded, placeholder }: { staff: TaskStaff[]; me: number; link?: Link_; onAdded: () => void; placeholder?: string }) {
  const blank = { title: "", assigneeId: me, dueOn: "", dueTime: "", kind: "todo", priority: "normal", repeat: "", details: "" };
  const [f, setF] = useState(blank);
  const [more, setMore] = useState(false);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  useEffect(() => setF((x) => ({ ...x, assigneeId: x.assigneeId || me })), [me]);

  async function add(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setFields({});
    try {
      await adminApi("/tasks", {
        method: "POST",
        body: {
          title: f.title,
          details: f.details,
          kind: f.kind,
          priority: f.priority,
          repeat: f.repeat,
          assigneeId: f.assigneeId,
          dueOn: f.dueOn || null,
          dueTime: f.dueTime || null,
          ...link,
        },
      });
      setF({ ...blank, assigneeId: f.assigneeId });
      setMore(false);
      onAdded();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(Object.keys(err.fields).length ? err.fields : { title: err.message });
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="tk-add" onSubmit={add}>
      <div className="tk-add-row">
        <input aria-label="New task" placeholder={placeholder ?? "Add a task, e.g. Call Sita about her offer"} value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} />
        <select aria-label="Assign to" value={f.assigneeId} onChange={(e) => setF({ ...f, assigneeId: Number(e.target.value) })}>
          <option value={0}>Nobody yet</option>
          {staff.map((s) => (
            <option key={s.id} value={s.id}>
              {s.id === me ? "Me" : s.name}
            </option>
          ))}
        </select>
        <input aria-label="Due date" type="date" value={f.dueOn} onChange={(e) => setF({ ...f, dueOn: e.target.value })} />
        <button className="btn btn-primary" disabled={busy || !f.title.trim()}>
          Add
        </button>
      </div>
      <div className="tk-quick">
        <button type="button" className="link-btn" onClick={() => setF({ ...f, dueOn: nepalToday() })}>
          Today
        </button>
        <button type="button" className="link-btn" onClick={() => setF({ ...f, dueOn: plusDays(1) })}>
          Tomorrow
        </button>
        <button type="button" className="link-btn" onClick={() => setF({ ...f, dueOn: plusDays(7) })}>
          In a week
        </button>
        <button type="button" className="link-btn" onClick={() => setMore(!more)}>
          {more ? "Fewer options" : "More options"}
        </button>
      </div>
      {more && (
        <div className="form-row tk-more">
          <div className="field">
            <label htmlFor="tk-kind">Type</label>
            <select id="tk-kind" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>
              {Object.entries(taskKindLabels).map(([k, l]) => (
                <option key={k} value={k}>
                  {l}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            <label htmlFor="tk-pri">Priority</label>
            <select id="tk-pri" value={f.priority} onChange={(e) => setF({ ...f, priority: e.target.value })}>
              <option value="low">Low</option>
              <option value="normal">Normal</option>
              <option value="high">High</option>
            </select>
          </div>
          <div className="field">
            <label htmlFor="tk-time">Time</label>
            <input id="tk-time" type="time" value={f.dueTime} onChange={(e) => setF({ ...f, dueTime: e.target.value })} />
          </div>
          <div className="field">
            <label htmlFor="tk-rep">Repeats</label>
            <select id="tk-rep" value={f.repeat} onChange={(e) => setF({ ...f, repeat: e.target.value })}>
              {Object.entries(taskRepeatLabels).map(([k, l]) => (
                <option key={k} value={k}>
                  {l}
                </option>
              ))}
            </select>
          </div>
          <div className="field tk-wide">
            <label htmlFor="tk-det">Details</label>
            <textarea id="tk-det" rows={2} value={f.details} onChange={(e) => setF({ ...f, details: e.target.value })} />
          </div>
        </div>
      )}
      {Object.values(fields).map((m) => (
        <span key={m} className="field-error">
          {m}
        </span>
      ))}
    </form>
  );
}

export function TaskRow({ t, onOpen, onChanged, showPerson = true, showAssignee = false }: { t: Task; onOpen: (id: number) => void; onChanged: () => void; showPerson?: boolean; showAssignee?: boolean }) {
  const [busy, setBusy] = useState(false);
  const done = t.status === "done";
  async function toggle() {
    setBusy(true);
    try {
      await adminApi(`/tasks/${t.id}/status`, { method: "POST", body: { status: done ? "open" : "done" } });
      onChanged();
    } finally {
      setBusy(false);
    }
  }
  return (
    <li className={`tk-row${done ? " tk-done" : ""}${t.status === "cancelled" ? " tk-cancelled" : ""}`}>
      <input type="checkbox" className="tk-check" checked={done} disabled={busy || t.status === "cancelled"} onChange={toggle} aria-label={done ? `Reopen ${t.title}` : `Mark ${t.title} done`} />
      <div className="tk-main">
        <button className="tk-title" onClick={() => onOpen(t.id)}>
          {t.priority === "high" && <span className="tk-high">High</span>}
          {t.title}
        </button>
        <div className="tk-meta">
          {t.kind !== "todo" && <span>{taskKindLabels[t.kind]}</span>}
          {showPerson && t.personName && (
            <span>
              {t.applicationId ? (
                <Link href={`/admin/applications/${t.applicationId}`}>{t.personName}</Link>
              ) : t.enquiryId ? (
                <Link href={`/admin/enquiries/${t.enquiryId}`}>{t.personName}</Link>
              ) : (
                t.personName
              )}
            </span>
          )}
          {showAssignee && <span>{t.assigneeName || "Nobody yet"}</span>}
          {t.repeat && <span>{taskRepeatLabels[t.repeat]}</span>}
          {t.commentCount > 0 && <span>{t.commentCount} comment{t.commentCount > 1 ? "s" : ""}</span>}
          {done && t.doneAt && <span>Done {formatDay(t.doneAt.slice(0, 10))}{t.doneBy && ` by ${t.doneBy}`}</span>}
          {t.status === "cancelled" && <span>Cancelled</span>}
        </div>
      </div>
      {t.dueOn && <span className={`tk-due${t.overdue ? " tk-late" : t.dueOn === nepalToday() && !done ? " tk-today" : ""}`}>{dueLabel(t)}</span>}
    </li>
  );
}

/** Modal with everything about one task: edit, status, comments, history. */
export function TaskDetail({ id, staff, onClose, onChanged }: { id: number; staff: TaskStaff[]; onClose: () => void; onChanged: () => void }) {
  const { user } = useAdmin();
  const [data, setData] = useState<{ task: Task; events: HistoryEvent[] } | null>(null);
  const [form, setForm] = useState<Task | null>(null);
  const [comment, setComment] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [msg, setMsg] = useState("");
  const apply = (d: { task: Task; events: HistoryEvent[] }) => {
    setData(d);
    setForm(d.task);
  };
  useEffect(() => {
    adminApi<{ task: Task; events: HistoryEvent[] }>(`/tasks/${id}`)
      .then(apply)
      .catch((e) => setError(e.message));
  }, [id]);
  useEffect(() => {
    const k = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", k);
    return () => window.removeEventListener("keydown", k);
  }, [onClose]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (!form) return;
    setFields({});
    setMsg("");
    try {
      apply(
        await adminApi(`/tasks/${id}`, {
          method: "PATCH",
          body: {
            title: form.title,
            details: form.details,
            kind: form.kind,
            priority: form.priority,
            repeat: form.repeat,
            assigneeId: form.assigneeId ?? 0,
            dueOn: form.dueOn ?? "",
            dueTime: form.dueTime ?? "",
          },
        }),
      );
      setMsg("Saved.");
      onChanged();
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    }
  }

  async function status(s: Task["status"]) {
    setError("");
    try {
      const r = await adminApi<{ task: Task; nextTaskId: number | null }>(`/tasks/${id}/status`, { method: "POST", body: { status: s } });
      const ev = await adminApi<{ task: Task; events: HistoryEvent[] }>(`/tasks/${id}`);
      apply(ev);
      setMsg(s === "done" ? (r.nextTaskId && r.task.repeat ? "Done. The next one is on your list." : "Done.") : s === "cancelled" ? "Cancelled." : "Reopened.");
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't change it.");
    }
  }

  async function addComment(e: React.FormEvent) {
    e.preventDefault();
    if (!comment.trim()) return;
    try {
      apply(await adminApi(`/tasks/${id}/comments`, { method: "POST", body: { body: comment } }));
      setComment("");
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't add the comment.");
    }
  }

  const t = data?.task;
  const open = t?.status === "open";
  const set = (patch: Partial<Task>) => form && setForm({ ...form, ...patch });
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal tk-modal" role="dialog" aria-modal="true" aria-labelledby="tk-h" onClick={(e) => e.stopPropagation()}>
        {!t || !form ? (
          error ? (
            <div className="alert alert-error">{error}</div>
          ) : (
            <div className="loading">Loading…</div>
          )
        ) : (
          <>
            <div className="tk-modal-head">
              <h2 id="tk-h">{open ? "Task" : t.status === "done" ? "Done" : "Cancelled"}</h2>
              <button className="link-btn" onClick={onClose} aria-label="Close">
                ✕
              </button>
            </div>
            {t.personName && (
              <p className="muted">
                About{" "}
                {t.applicationId ? (
                  <Link href={`/admin/applications/${t.applicationId}`}>
                    {t.personName} · {t.application}
                  </Link>
                ) : t.enquiryId ? (
                  <Link href={`/admin/enquiries/${t.enquiryId}`}>{t.personName}</Link>
                ) : (
                  t.personName
                )}
              </p>
            )}
            {error && <div className="alert alert-error">{error}</div>}
            {msg && <div className="alert alert-ok">{msg}</div>}
            {t.nextTaskId && t.status === "done" && (
              <p className="muted">
                Next one: <button className="link-btn" onClick={() => (window.location.href = `/admin/tasks?task=${t.nextTaskId}`)}>open it</button>
              </p>
            )}
            <form onSubmit={save}>
              <fieldset disabled={!open} className="pi-fieldset">
                <div className="field">
                  <label htmlFor="td-title">Task</label>
                  <input id="td-title" value={form.title} onChange={(e) => set({ title: e.target.value })} />
                  {fields.title && <span className="field-error">{fields.title}</span>}
                </div>
                <div className="form-row">
                  <div className="field">
                    <label htmlFor="td-who">Assigned to</label>
                    <select id="td-who" value={form.assigneeId ?? 0} onChange={(e) => set({ assigneeId: Number(e.target.value) || null })}>
                      <option value={0}>Nobody yet</option>
                      {staff.map((s) => (
                        <option key={s.id} value={s.id}>
                          {s.id === user.id ? `Me (${s.name})` : s.name}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className="field">
                    <label htmlFor="td-due">Due</label>
                    <input id="td-due" type="date" value={form.dueOn ?? ""} onChange={(e) => set({ dueOn: e.target.value || null, dueTime: e.target.value ? form.dueTime : null })} />
                    {fields.dueOn && <span className="field-error">{fields.dueOn}</span>}
                  </div>
                  <div className="field">
                    <label htmlFor="td-time">Time</label>
                    <input id="td-time" type="time" value={form.dueTime ?? ""} disabled={!form.dueOn} onChange={(e) => set({ dueTime: e.target.value || null })} />
                    {fields.dueTime && <span className="field-error">{fields.dueTime}</span>}
                  </div>
                </div>
                <div className="form-row">
                  <div className="field">
                    <label htmlFor="td-kind">Type</label>
                    <select id="td-kind" value={form.kind} onChange={(e) => set({ kind: e.target.value as Task["kind"] })}>
                      {Object.entries(taskKindLabels).map(([k, l]) => (
                        <option key={k} value={k}>
                          {l}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className="field">
                    <label htmlFor="td-pri">Priority</label>
                    <select id="td-pri" value={form.priority} onChange={(e) => set({ priority: e.target.value as Task["priority"] })}>
                      <option value="low">Low</option>
                      <option value="normal">Normal</option>
                      <option value="high">High</option>
                    </select>
                  </div>
                  <div className="field">
                    <label htmlFor="td-rep">Repeats</label>
                    <select id="td-rep" value={form.repeat} onChange={(e) => set({ repeat: e.target.value as Task["repeat"] })}>
                      {Object.entries(taskRepeatLabels).map(([k, l]) => (
                        <option key={k} value={k}>
                          {l}
                        </option>
                      ))}
                    </select>
                    {fields.repeat && <span className="field-error">{fields.repeat}</span>}
                  </div>
                </div>
                <div className="field">
                  <label htmlFor="td-det">Details</label>
                  <textarea id="td-det" rows={3} value={form.details} onChange={(e) => set({ details: e.target.value })} />
                </div>
              </fieldset>
              <div className="vp-actions">
                {open && <button className="btn btn-light">Save changes</button>}
                {open && (
                  <button type="button" className="btn btn-primary" onClick={() => status("done")}>
                    Mark done
                  </button>
                )}
                {open && (
                  <button type="button" className="link-btn vp-del" onClick={() => status("cancelled")}>
                    Cancel task
                  </button>
                )}
                {!open && (
                  <button type="button" className="btn btn-light" onClick={() => status("open")}>
                    Reopen
                  </button>
                )}
              </div>
            </form>
            <h3 className="vp-h">Comments</h3>
            <ul className="tk-comments">
              {t.comments?.map((c) => (
                <li key={c.id}>
                  <div className="tk-c-head">
                    <strong>{c.author || "Someone"}</strong> <span className="muted">{new Date(c.createdAt).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}</span>
                    {(c.authorId === user.id || can(user, "tasks.all")) && (
                      <button
                        className="link-btn vp-del"
                        onClick={async () => {
                          try {
                            apply(await adminApi(`/tasks/${id}/comments/${c.id}`, { method: "DELETE" }));
                          } catch (e) {
                            setError(e instanceof Error ? e.message : "Couldn't remove.");
                          }
                        }}
                      >
                        Remove
                      </button>
                    )}
                  </div>
                  <p className="iv-pre">{c.body}</p>
                </li>
              ))}
            </ul>
            <form className="tk-comment-form" onSubmit={addComment}>
              <textarea aria-label="Add a comment" rows={2} placeholder="Add a note, e.g. what was said on the call" value={comment} onChange={(e) => setComment(e.target.value)} />
              <button className="btn btn-light btn-sm" disabled={!comment.trim()}>
                Comment
              </button>
            </form>
            <details className="tk-history">
              <summary>History</summary>
              <HistoryList items={data.events} />
              <p className="muted">
                Added by {t.createdBy || "someone"} on {formatDay(t.createdAt.slice(0, 10))}
              </p>
            </details>
          </>
        )}
      </div>
    </div>
  );
}

/** Tasks about one enquiry or application, with a quick add. */
export function TasksPanel({ enquiryId, applicationId }: { enquiryId?: number; applicationId?: number }) {
  const { user, refreshTasks } = useAdmin();
  const [summary] = useTaskSummary();
  const [items, setItems] = useState<Task[] | null>(null);
  const [showDone, setShowDone] = useState(false);
  const [openId, setOpenId] = useState<number | null>(null);
  const q = enquiryId ? `enquiry=${enquiryId}` : `application=${applicationId}`;
  const load = () =>
    adminApi<Paged<Task>>(`/tasks?${q}&status=${showDone ? "all" : "open"}&pageSize=100`)
      .then((d) => setItems(d.items))
      .catch(() => setItems([]));
  useEffect(() => void load(), [q, showDone]);
  const changed = () => {
    void load();
    refreshTasks();
  };
  return (
    <section className="panel" id="tasks">
      <div className="ad-head">
        <h2>Tasks</h2>
        <label className="check-row tk-toggle">
          <input type="checkbox" checked={showDone} onChange={(e) => setShowDone(e.target.checked)} /> Show done
        </label>
      </div>
      {summary && <QuickAdd staff={summary.staff} me={user.id} link={{ enquiryId, applicationId }} onAdded={changed} placeholder="Add a task about this student" />}
      {items && items.length === 0 && <p className="muted">No {showDone ? "" : "open "}tasks.</p>}
      <ul className="tk-list">
        {items?.map((t) => <TaskRow key={t.id} t={t} onOpen={setOpenId} onChanged={changed} showPerson={false} showAssignee />)}
      </ul>
      {openId && summary && <TaskDetail id={openId} staff={summary.staff} onClose={() => setOpenId(null)} onChanged={changed} />}
    </section>
  );
}
