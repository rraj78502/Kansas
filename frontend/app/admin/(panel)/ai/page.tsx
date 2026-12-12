"use client";

import { useEffect, useState } from "react";
import { AdminApiError, adminApi, formatDate, formatNumber, type AIOverview, type AISettings, type AIUsage, type ToolsFigures } from "@/lib/admin";

const featureLabel: Record<string, string> = { chat: "AI chat", practice: "Interview scoring" };

function UsageTable({ rows, empty }: { rows: AIUsage[]; empty: string }) {
  if (!rows.length) return <p className="muted">{empty}</p>;
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Feature</th>
            <th className="num">Calls</th>
            <th className="num">Input tokens</th>
            <th className="num">Output tokens</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((u) => (
            <tr key={u.feature}>
              <td>{featureLabel[u.feature] ?? u.feature}</td>
              <td className="num">{formatNumber(u.calls)}</td>
              <td className="num">{formatNumber(u.inputTokens)}</td>
              <td className="num">{formatNumber(u.outputTokens)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Num({ id, label, value, onChange, error, hint, step }: { id: string; label: string; value: number; onChange: (n: number) => void; error?: string; hint?: string; step?: string }) {
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <input id={id} type="number" inputMode="decimal" step={step ?? "1"} min="0" value={Number.isFinite(value) ? value : ""} onChange={(e) => onChange(e.target.valueAsNumber)} aria-invalid={!!error} />
      {hint && <p className="hint">{hint}</p>}
      {error && <p className="field-error">{error}</p>}
    </div>
  );
}

function Text({ id, label, value, onChange, error, hint, type = "text" }: { id: string; label: string; value: string; onChange: (s: string) => void; error?: string; hint?: string; type?: string }) {
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <input id={id} type={type} value={value} onChange={(e) => onChange(e.target.value)} aria-invalid={!!error} />
      {hint && <p className="hint">{hint}</p>}
      {error && <p className="field-error">{error}</p>}
    </div>
  );
}

export default function AIPage() {
  const [ai, setAI] = useState<AIOverview | null>(null);
  const [settings, setSettings] = useState<AISettings | null>(null);
  const [tools, setTools] = useState<ToolsFigures | null>(null);
  const [toolsUpdated, setToolsUpdated] = useState<string | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<{ which: string; ok: boolean; text: string } | null>(null);
  const [saving, setSaving] = useState("");

  useEffect(() => {
    adminApi<AIOverview>("/ai").then((d) => { setAI(d); setSettings(d.settings); }).catch((e) => setMsg({ which: "load", ok: false, text: e.message }));
    adminApi<{ tools: ToolsFigures; updatedAt: string | null }>("/tools").then((d) => { setTools(d.tools); setToolsUpdated(d.updatedAt); }).catch(() => {});
  }, []);

  async function saveAI(e: React.FormEvent) {
    e.preventDefault();
    setSaving("ai"); setErrors({}); setMsg(null);
    try {
      const d = await adminApi<AIOverview>("/ai", { method: "PUT", body: settings });
      setAI(d); setSettings(d.settings);
      setMsg({ which: "ai", ok: true, text: "AI settings saved." });
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setErrors(err.fields);
      setMsg({ which: "ai", ok: false, text: err instanceof Error ? err.message : "Couldn't save." });
    } finally { setSaving(""); }
  }

  async function saveTools(e: React.FormEvent) {
    e.preventDefault();
    setSaving("tools"); setErrors({}); setMsg(null);
    try {
      const d = await adminApi<{ tools: ToolsFigures; updatedAt: string }>("/tools", { method: "PUT", body: tools });
      setTools(d.tools); setToolsUpdated(d.updatedAt);
      setMsg({ which: "tools", ok: true, text: "Figures saved. The website calculator now uses them." });
    } catch (err) {
      if (err instanceof AdminApiError && Object.keys(err.fields).length) setErrors(err.fields);
      setMsg({ which: "tools", ok: false, text: err instanceof Error ? err.message : "Couldn't save." });
    } finally { setSaving(""); }
  }

  if (!ai || !settings || !tools) return msg ? <div className="alert alert-error">{msg.text}</div> : <div className="loading">Loading…</div>;
  const set = (k: keyof AISettings) => (v: number | boolean) => setSettings({ ...settings, [k]: v });
  const uk = (k: keyof ToolsFigures["uk"]) => (v: string | number) => setTools({ ...tools, uk: { ...tools.uk, [k]: v } });
  const au = (k: keyof ToolsFigures["au"]) => (v: string | number) => setTools({ ...tools, au: { ...tools.au, [k]: v } });
  const rates = (k: keyof ToolsFigures["rates"]) => (v: string | number) => setTools({ ...tools, rates: { ...tools.rates, [k]: v } });
  const today = new Date().toISOString().slice(0, 10);
  const status = (which: string) => msg?.which === which && <span style={{ color: msg.ok ? "#047857" : "#b91c1c", fontWeight: 700 }} role="status">{msg.text}</span>;

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>AI & tool figures</h1>
          <p>Limits for the AI assistant and interview scoring, and the official figures behind the funding calculator.</p>
        </div>
      </div>

      {!ai.configured && (
        <div className="alert alert-warn">
          AI is not connected: add <code>ANTHROPIC_API_KEY</code> to the API server&apos;s environment and restart it. Until then the AI assistant and interview scoring stay hidden on the website.
        </div>
      )}

      <form className="panel" onSubmit={saveAI} noValidate>
        <div className="panel-head">
          <div>
            <h2>AI assistant and interview scoring</h2>
            <span className="muted">{ai.configured ? `Connected · model ${ai.model}` : "Not connected"}</span>
          </div>
        </div>
        <div className="form-grid">
          <label className="toggle"><input type="checkbox" checked={settings.chatEnabled} onChange={(e) => set("chatEnabled")(e.target.checked)} /> AI assistant on the website</label>
          <label className="toggle"><input type="checkbox" checked={settings.practiceEnabled} onChange={(e) => set("practiceEnabled")(e.target.checked)} /> AI scoring for interview practice</label>
          <label className="toggle"><input type="checkbox" checked={settings.ieltsEnabled} onChange={(e) => set("ieltsEnabled")(e.target.checked)} /> AI feedback on IELTS writing and speaking</label>
          <Num id="chatMax" label="Questions per chat" value={settings.chatMaxMessages} onChange={set("chatMaxMessages")} error={errors.chatMaxMessages} hint="After this, the visitor is asked to start a new chat or talk to a counsellor." />
          <Num id="chatDaily" label="Chat questions per visitor per day" value={settings.chatDailyPerVisitor} onChange={set("chatDailyPerVisitor")} error={errors.chatDailyPerVisitor} />
          <Num id="practiceDaily" label="Scored practice sessions per student per day" value={settings.practiceDailyPerStudent} onChange={set("practiceDailyPerStudent")} error={errors.practiceDailyPerStudent} />
          <Num id="dailyCalls" label="Site-wide AI calls per day" value={settings.dailyCallLimit} onChange={set("dailyCallLimit")} error={errors.dailyCallLimit} hint="A safety cap on cost. When reached, AI features pause until midnight (Nepal time)." />
        </div>
        <div className="save-bar">
          <button className="btn btn-primary" disabled={saving === "ai"}>{saving === "ai" ? "Saving…" : "Save AI settings"}</button>
          {status("ai")}
        </div>
      </form>

      <section className="panel">
        <h2>Usage</h2>
        <h3 className="sub-head">Today</h3>
        <UsageTable rows={ai.today} empty="No AI calls yet today." />
        <h3 className="sub-head">Last 30 days</h3>
        <UsageTable rows={ai.last30Days} empty="No AI calls in the last 30 days." />
      </section>

      <form className="panel" onSubmit={saveTools} noValidate>
        <div className="panel-head">
          <div>
            <h2>Funding calculator figures</h2>
            <span className="muted">{toolsUpdated ? `Last saved ${formatDate(toolsUpdated)}` : "Using the built-in figures"}. Check the official pages and update the date each time you confirm them.</span>
          </div>
        </div>
        <h3 className="sub-head">United Kingdom (GBP)</h3>
        <div className="form-grid">
          <Num id="ukL" label="Living costs per month, London (£)" value={tools.uk.londonMonthly} onChange={uk("londonMonthly")} error={errors["uk.londonMonthly"]} />
          <Num id="ukO" label="Living costs per month, outside London (£)" value={tools.uk.outsideMonthly} onChange={uk("outsideMonthly")} error={errors["uk.outsideMonthly"]} />
          <Num id="ukM" label="Maximum months counted" value={tools.uk.maxMonths} onChange={uk("maxMonths")} error={errors["uk.maxMonths"]} />
          <Num id="ukH" label="Days the money must be held" value={tools.uk.holdDays} onChange={uk("holdDays")} error={errors["uk.holdDays"]} />
          <Text id="ukS" label="Official source" type="url" value={tools.uk.sourceUrl} onChange={uk("sourceUrl")} error={errors["uk.sourceUrl"]} />
          <div className="field">
            <label htmlFor="ukV">Last checked on</label>
            <div className="inline-field">
              <input id="ukV" type="date" value={tools.uk.verifiedOn} onChange={(e) => uk("verifiedOn")(e.target.value)} aria-invalid={!!errors["uk.verifiedOn"]} />
              <button type="button" className="btn btn-light" onClick={() => uk("verifiedOn")(today)}>Today</button>
            </div>
            {errors["uk.verifiedOn"] && <p className="field-error">{errors["uk.verifiedOn"]}</p>}
          </div>
        </div>
        <h3 className="sub-head">Australia (AUD, per year)</h3>
        {!tools.au.verifiedOn && <div className="alert alert-warn">These Australian figures haven&apos;t been confirmed. The website shows a warning until you add a &ldquo;last checked&rdquo; date.</div>}
        <div className="form-grid">
          <Num id="auL" label="Student living costs (A$)" value={tools.au.living} onChange={au("living")} error={errors["au.living"]} />
          <Num id="auP" label="Partner (A$)" value={tools.au.partner} onChange={au("partner")} error={errors["au.partner"]} />
          <Num id="auC" label="Each child (A$)" value={tools.au.child} onChange={au("child")} error={errors["au.child"]} />
          <Text id="auS" label="Official source" type="url" value={tools.au.sourceUrl} onChange={au("sourceUrl")} error={errors["au.sourceUrl"]} />
          <div className="field">
            <label htmlFor="auV">Last checked on</label>
            <div className="inline-field">
              <input id="auV" type="date" value={tools.au.verifiedOn} onChange={(e) => au("verifiedOn")(e.target.value)} aria-invalid={!!errors["au.verifiedOn"]} />
              <button type="button" className="btn btn-light" onClick={() => au("verifiedOn")(today)}>Today</button>
            </div>
            {errors["au.verifiedOn"] && <p className="field-error">{errors["au.verifiedOn"]}</p>}
          </div>
        </div>
        <h3 className="sub-head">Exchange rates (optional)</h3>
        <p className="muted">Fill these in to show rupee amounts. Leave at 0 to hide them.</p>
        <div className="form-grid">
          <Num id="rG" label="Rupees per £1" step="0.01" value={tools.rates.gbp} onChange={rates("gbp")} error={errors["rates.gbp"]} />
          <Num id="rA" label="Rupees per A$1" step="0.01" value={tools.rates.aud} onChange={rates("aud")} error={errors["rates.aud"]} />
          <div className="field">
            <label htmlFor="rD">Rates as of</label>
            <input id="rD" type="date" value={tools.rates.asOf} onChange={(e) => rates("asOf")(e.target.value)} aria-invalid={!!errors["rates.asOf"]} />
            {errors["rates.asOf"] && <p className="field-error">{errors["rates.asOf"]}</p>}
          </div>
        </div>
        <div className="save-bar">
          <button className="btn btn-primary" disabled={saving === "tools"}>{saving === "tools" ? "Saving…" : "Save figures"}</button>
          {status("tools")}
        </div>
      </form>
    </>
  );
}
