"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import {
  AdminApiError,
  adminApi,
  automationStepText,
  automationWhen,
  formatDateTime,
  type Automation,
  type AutomationOptions,
} from "@/lib/admin";

type ListResponse = AutomationOptions & { automations: Automation[] };

export default function AutomationsPage() {
  const [data, setData] = useState<ListResponse | null>(null);
  const [msg, setMsg] = useState<{ kind: "ok" | "error"; text: string } | null>(null);
  useEffect(() => {
    adminApi<ListResponse>("/automations")
      .then(setData)
      .catch((e) => setMsg({ kind: "error", text: e.message }));
  }, []);

  async function toggle(a: Automation) {
    setMsg(null);
    try {
      const out = await adminApi<Automation>(`/automations/${a.id}/enabled`, { method: "PUT", body: { on: !a.enabled } });
      setData((d) => d && { ...d, automations: d.automations.map((x) => (x.id === a.id ? out : x)) });
      setMsg({ kind: "ok", text: out.enabled ? `“${out.name}” is on. It applies to what happens from now on.` : `“${out.name}” is off.` });
    } catch (e) {
      const fields = e instanceof AdminApiError ? Object.values(e.fields) : [];
      setMsg({ kind: "error", text: [e instanceof Error ? e.message : "Couldn't switch it.", ...fields].join(" ") });
    }
  }

  const usesMessages = data?.automations.some((a) => a.enabled && a.steps.some((s) => s.type === "message"));
  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Automations</h1>
          <p>Rules that do routine steps for you: give new enquiries to a counsellor, add a follow-up task, send a template when a visa is granted.</p>
        </div>
        <div className="vp-actions">
          <Link className="btn btn-primary" href="/admin/automations/new">
            New automation
          </Link>
        </div>
      </div>
      {msg && (
        <div className={`alert alert-${msg.kind}`} role={msg.kind === "error" ? "alert" : "status"}>
          {msg.text}
        </div>
      )}
      {data && usesMessages && (!data.email || !data.sms) && (
        <div className="alert alert-warn">
          {!data.email && !data.sms ? "Email and SMS are" : !data.email ? "Email is" : "SMS is"} not set up on the server yet. Messages from automations wait and go out once it is (if within 7 days).
        </div>
      )}
      {!data ? (
        <p className="muted">Loading…</p>
      ) : data.automations.length === 0 ? (
        <section className="panel au-empty">
          <h2>No automations yet</h2>
          <p className="muted">Start from an example, such as sharing new enquiries between counsellors, and change it to suit you. A new automation stays off until you switch it on.</p>
          <Link className="btn btn-primary" href="/admin/automations/new">
            Create the first one
          </Link>
        </section>
      ) : (
        <div className="au-list">
          {data.automations.map((a) => (
            <section key={a.id} className={`panel au-card${a.enabled ? " on" : ""}`}>
              <div className="au-card-head">
                <h2>
                  <Link href={`/admin/automations/${a.id}`}>{a.name}</Link>
                </h2>
                <button className={`lf-toggle${a.enabled ? " on" : ""}`} role="switch" aria-checked={a.enabled} aria-label={`${a.name}: ${a.enabled ? "on" : "off"}`} onClick={() => toggle(a)}>
                  <span />
                  {a.enabled ? "On" : "Off"}
                </button>
              </div>
              <p className="au-when">{automationWhen(a.trigger, a.conditions, data)}:</p>
              <ol className="au-steps-text">
                {a.steps.map((s, i) => (
                  <li key={i}>{automationStepText(s, data)}</li>
                ))}
              </ol>
              <p className="au-meta muted">
                {a.runs30 === 0 ? "No runs in the last 30 days" : `${a.runs30} ${a.runs30 === 1 ? "run" : "runs"} in the last 30 days`}
                {a.problems30 > 0 && (
                  <>
                    {" · "}
                    <Link className="au-problem" href={`/admin/automations/${a.id}#runs`}>
                      {a.problems30} with a problem
                    </Link>
                  </>
                )}
                {a.lastRun && ` · last ${formatDateTime(a.lastRun)}`}
              </p>
            </section>
          ))}
        </div>
      )}
    </>
  );
}
