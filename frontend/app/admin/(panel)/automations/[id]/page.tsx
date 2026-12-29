"use client";

import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import AutomationEditor, { saveErrors, type AutomationDraft } from "@/components/admin/AutomationEditor";
import {
  AdminApiError,
  adminApi,
  automationRunLabels,
  formatDateTime,
  type Automation,
  type AutomationOptions,
  type AutomationRun,
} from "@/lib/admin";

type Detail = AutomationOptions & { automation: Automation; runs: AutomationRun[] };
const outcomeLabels = { done: "Done", skipped: "Skipped", failed: "Failed" } as const;
const stepNames: Record<string, string> = { assign: "Give to staff", task: "Task", message: "Message", load: "Record" };

export default function AutomationPage() {
  return (
    <Suspense fallback={<p className="muted">Loading…</p>}>
      <AutomationDetail />
    </Suspense>
  );
}

function AutomationDetail() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const created = useSearchParams().get("created") === "1";
  const [data, setData] = useState<Detail | null>(null);
  const [error, setError] = useState("");
  const [msg, setMsg] = useState<{ kind: "ok" | "error"; text: string } | null>(created ? { kind: "ok", text: "Saved. It is off: switch it on when you're ready." } : null);
  const [dirty, setDirty] = useState(false);
  const [version, setVersion] = useState(0);

  const load = useCallback(
    () =>
      adminApi<Detail>(`/automations/${id}`)
        .then(setData)
        .catch((e) => setError(e.message)),
    [id],
  );
  useEffect(() => {
    void load();
  }, [load]);

  async function save(d: AutomationDraft) {
    try {
      const a = await adminApi<Automation>(`/automations/${id}`, { method: "PUT", body: d });
      setData((x) => x && { ...x, automation: a });
      setMsg({ kind: "ok", text: a.enabled ? "Saved. The change applies from now on." : "Saved." });
      return null;
    } catch (e) {
      return saveErrors(e);
    }
  }

  async function toggle() {
    if (!data) return;
    setMsg(null);
    try {
      const a = await adminApi<Automation>(`/automations/${id}/enabled`, { method: "PUT", body: { on: !data.automation.enabled } });
      setData({ ...data, automation: a });
      setMsg({ kind: "ok", text: a.enabled ? "On. It applies to enquiries and applications from now on, not to earlier ones." : "Off. Nothing more will be done until you switch it on again." });
    } catch (e) {
      const fields = e instanceof AdminApiError ? Object.values(e.fields) : [];
      setMsg({ kind: "error", text: [e instanceof Error ? e.message : "Couldn't switch it.", ...fields].join(" ") });
    }
  }

  async function duplicate() {
    if (!data) return;
    const a = data.automation;
    try {
      const copy = await adminApi<Automation>("/automations", {
        method: "POST",
        body: { name: `Copy of ${a.name}`.slice(0, 80), trigger: a.trigger, conditions: a.conditions, steps: a.steps },
      });
      router.push(`/admin/automations/${copy.id}?created=1`);
      setData(null);
      setVersion((v) => v + 1);
    } catch (e) {
      setMsg({ kind: "error", text: e instanceof Error ? e.message : "Couldn't copy it." });
    }
  }

  async function remove() {
    if (!data || !window.confirm(`Delete “${data.automation.name}”? The tasks and messages it already made are kept.`)) return;
    try {
      await adminApi(`/automations/${id}`, { method: "DELETE" });
      router.push("/admin/automations");
    } catch (e) {
      setMsg({ kind: "error", text: e instanceof Error ? e.message : "Couldn't delete it." });
    }
  }

  if (!data) return error ? <div className="alert alert-error">{error}</div> : <p className="muted">Loading…</p>;
  const a = data.automation;
  return (
    <>
      <Link href="/admin/automations" className="back-link">
        ← Automations
      </Link>
      <div className="admin-head">
        <div>
          <h1>{a.name}</h1>
          <p>
            {a.enabled && a.activeSince ? `On since ${formatDateTime(a.activeSince)}` : "Off"}
            {a.updatedBy && ` · last changed by ${a.updatedBy}`}
          </p>
        </div>
        <div className="vp-actions">
          <button className="link-btn vp-del" onClick={remove}>
            Delete
          </button>
          <button className="btn btn-light" onClick={duplicate}>
            Duplicate
          </button>
          <button
            className={`lf-toggle au-head-toggle${a.enabled ? " on" : ""}`}
            role="switch"
            aria-checked={a.enabled}
            aria-label={`${a.name}: ${a.enabled ? "on" : "off"}`}
            disabled={dirty}
            title={dirty ? "Save your changes first" : undefined}
            onClick={toggle}
          >
            <span />
            {a.enabled ? "On" : "Off"}
          </button>
        </div>
      </div>
      {dirty && <p className="au-dirty muted">You have unsaved changes. Save them before switching it on or off.</p>}
      {msg && (
        <div className={`alert alert-${msg.kind}`} role={msg.kind === "error" ? "alert" : "status"}>
          {msg.text}
        </div>
      )}
      <AutomationEditor
        key={`${a.id}-${version}`}
        initial={{ name: a.name, trigger: a.trigger, conditions: a.conditions, steps: a.steps }}
        options={data}
        onSave={save}
        onDirty={setDirty}
      />

      <section className="panel" id="runs">
        <div className="panel-head">
          <h2>Runs</h2>
          <button className="btn btn-light btn-sm" onClick={() => void load()}>
            Refresh
          </button>
        </div>
        <p className="panel-desc">The last 100 times it ran, newest first.</p>
        {data.runs.length === 0 ? (
          <p className="muted">{a.enabled ? "Nothing yet. It runs within about half a minute of a matching enquiry or stage change." : "It hasn't run yet."}</p>
        ) : (
          <div className="table-wrap">
            <table className="au-runs">
              <thead>
                <tr>
                  <th>When</th>
                  <th>For</th>
                  <th>Result</th>
                  <th>What happened</th>
                </tr>
              </thead>
              <tbody>
                {data.runs.map((r) => (
                  <tr key={r.id}>
                    <td className="muted">{formatDateTime(r.createdAt)}</td>
                    <td>
                      {r.applicationId ? (
                        <Link href={`/admin/applications/${r.applicationId}`}>{r.personName || "Application"}</Link>
                      ) : r.enquiryId ? (
                        <Link href={`/admin/enquiries/${r.enquiryId}`}>{r.personName || "Enquiry"}</Link>
                      ) : (
                        <span className="muted">Deleted</span>
                      )}
                      <div className="muted au-run-kind">{r.applicationId ? "Application" : "Enquiry"}</div>
                    </td>
                    <td>
                      <span className={`au-run au-run-${r.status}`}>{automationRunLabels[r.status]}</span>
                    </td>
                    <td>
                      <ul className="au-run-steps">
                        {r.steps.map((s, i) => (
                          <li key={i} className={`au-out-${s.outcome}`}>
                            <strong>
                              {stepNames[s.type] ?? s.type}: {outcomeLabels[s.outcome]}.
                            </strong>{" "}
                            {s.note}
                          </li>
                        ))}
                      </ul>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}
