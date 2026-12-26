"use client";

import { useEffect, useState } from "react";
import { useAdmin } from "@/components/admin/AdminShell";
import { AdminApiError, adminApi, can, formatDateTime, type ExchangeRate } from "@/lib/admin";

const staleDays = 14;

/** Rupees per unit of each currency. Quotes copy these when they are sent, so a sent quote never changes. */
export default function ExchangeRatesPage() {
  const { user } = useAdmin();
  const editable = can(user, "settings.manage");
  const [items, setItems] = useState<ExchangeRate[] | null>(null);
  const [values, setValues] = useState<Record<string, string>>({});
  const [newCode, setNewCode] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  function show(list: ExchangeRate[]) {
    setItems(list);
    setValues(Object.fromEntries(list.map((r) => [r.currency, r.nprPerUnit == null ? "" : String(r.nprPerUnit)])));
  }
  useEffect(() => {
    adminApi<{ items: ExchangeRate[] }>("/exchange-rates")
      .then((r) => show(r.items))
      .catch((e) => setError(e.message));
  }, []);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError("");
    setNote("");
    setFields({});
    const rates: Record<string, number | null> = {};
    for (const [c, v] of Object.entries(values)) rates[c] = v.trim() === "" ? null : Number(v);
    const code = newCode.trim().toUpperCase();
    if (code) rates[code] = rates[code] ?? null;
    try {
      const r = await adminApi<{ items: ExchangeRate[] }>("/exchange-rates", { method: "PUT", body: { rates } });
      show(r.items);
      setNewCode("");
      setNote("Saved. New quotes use these rates from now on; quotes already sent keep theirs.");
    } catch (err) {
      if (err instanceof AdminApiError) setFields(err.fields);
      setError(err instanceof Error ? err.message : "Couldn't save.");
    } finally {
      setSaving(false);
    }
  }

  const old = (r: ExchangeRate) => r.nprPerUnit != null && Date.now() - new Date(r.updatedAt).getTime() > staleDays * 86400000;
  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Exchange rates</h1>
          <p>How many Nepali rupees one unit of each currency is worth. Check them against your bank&apos;s rate before sending quotes.</p>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}
      {note && <div className="alert alert-ok">{note}</div>}
      <form className="panel" onSubmit={save} style={{ maxWidth: 640 }}>
        {!items ? (
          <p className="muted">Loading…</p>
        ) : (
          <table>
            <thead>
              <tr>
                <th>Currency</th>
                <th>NPR for 1 unit</th>
                <th>Last changed</th>
              </tr>
            </thead>
            <tbody>
              {items.map((r) => (
                <tr key={r.currency}>
                  <td>
                    <strong>{r.currency}</strong>
                  </td>
                  <td>
                    <input
                      type="number"
                      step="0.0001"
                      min={0}
                      inputMode="decimal"
                      aria-label={`NPR for 1 ${r.currency}`}
                      value={values[r.currency] ?? ""}
                      disabled={!editable}
                      onChange={(e) => setValues({ ...values, [r.currency]: e.target.value })}
                      aria-invalid={fields[r.currency] ? true : undefined}
                      style={{ maxWidth: 160 }}
                    />
                    {fields[r.currency] && <span className="field-error">{fields[r.currency]}</span>}
                  </td>
                  <td>
                    {r.nprPerUnit == null ? (
                      <span className="pill-warn">Not set</span>
                    ) : (
                      <>
                        {formatDateTime(r.updatedAt)}
                        {r.updatedByName && <span className="sub">{r.updatedByName}</span>}
                        {old(r) && <span className="pill-warn in-mini">Check the rate</span>}
                      </>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {editable && (
          <>
            <div className="field" style={{ maxWidth: 260, marginTop: "1rem" }}>
              <label htmlFor="er-new">Add a currency (3-letter code)</label>
              <input id="er-new" value={newCode} maxLength={3} placeholder="e.g. JPY" onChange={(e) => setNewCode(e.target.value.toUpperCase())} />
            </div>
            <button className="btn btn-primary" disabled={saving}>
              {saving ? "Saving…" : "Save rates"}
            </button>
          </>
        )}
        {!editable && <p className="hint">Only staff who manage settings can change the rates.</p>}
      </form>
    </>
  );
}
