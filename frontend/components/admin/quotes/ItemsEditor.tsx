"use client";

import { quoteKindLabels, type QuoteItem, type QuoteItemKind, type Service } from "@/lib/admin";

const kinds: QuoteItemKind[] = ["kansas", "third_party", "discount"];
const blankLine = (kind: QuoteItemKind): QuoteItem => ({
  kind,
  label: "",
  paidTo: "",
  note: "",
  currency: "NPR",
  amount: null,
  optional: false,
  serviceId: null,
});

/**
 * Edits the lines of a quote or template, grouped as Kansas fees / Paid to
 * others / Discount. Errors come keyed "items.<index>" as the API sends them.
 */
export default function ItemsEditor({
  items,
  onChange,
  currencies,
  services,
  rates,
  errors = {},
  templateMode = false,
}: {
  items: QuoteItem[];
  onChange: (items: QuoteItem[]) => void;
  currencies: string[];
  services: Service[];
  rates: Record<string, number>;
  errors?: Record<string, string>;
  templateMode?: boolean;
}) {
  const set = (n: number, change: Partial<QuoteItem>) => onChange(items.map((it, i) => (i === n ? { ...it, ...change } : it)));
  const move = (n: number, dir: -1 | 1) => {
    const list = [...items];
    [list[n], list[n + dir]] = [list[n + dir], list[n]];
    onChange(list);
  };

  return (
    <div className="qe-items">
      {kinds.map((kind) => {
        const rows = items.map((it, n) => ({ it, n })).filter((r) => r.it.kind === kind);
        return (
          <fieldset key={kind} className={`qe-group qe-${kind}`}>
            <legend>
              {quoteKindLabels[kind]}
              {kind === "third_party" && <small> Tuition, visa and government fees, living costs to show: always shown to the lead as estimates.</small>}
            </legend>
            {rows.length === 0 && <p className="muted qe-none">None.</p>}
            {rows.map(({ it, n }) => {
              const rate = it.currency === "NPR" ? 1 : rates[it.currency];
              const inNpr = it.amount != null && rate ? Math.round(it.amount * rate) : null;
              return (
                <div key={n} className={`qe-line${errors[`items.${n}`] ? " qe-bad" : ""}`}>
                  <div className="qe-main">
                    <input
                      aria-label="What it is"
                      placeholder={kind === "discount" ? "e.g. Seminar discount" : kind === "kansas" ? "e.g. Student Visa service" : "e.g. Tuition fee, first year"}
                      value={it.label}
                      maxLength={120}
                      onChange={(e) => set(n, { label: e.target.value })}
                    />
                    {kind === "third_party" && (
                      <input aria-label="Paid to" placeholder="Paid to (e.g. University)" value={it.paidTo} maxLength={80} onChange={(e) => set(n, { paidTo: e.target.value })} />
                    )}
                    {kind === "kansas" && (
                      <select
                        aria-label="Service"
                        value={it.serviceId ?? 0}
                        onChange={(e) => {
                          const id = Number(e.target.value) || null;
                          const sv = services.find((s) => s.id === id);
                          set(n, {
                            serviceId: id,
                            label: it.label || (sv ? `${sv.name} service` : ""),
                            amount: it.amount == null && sv?.feeNpr != null ? sv.feeNpr : it.amount,
                          });
                        }}
                      >
                        <option value={0}>No service linked</option>
                        {services.map((s) => (
                          <option key={s.id} value={s.id}>
                            {s.name}
                            {s.feeNpr != null ? ` (NPR ${s.feeNpr.toLocaleString("en-IN")})` : ""}
                          </option>
                        ))}
                      </select>
                    )}
                    <input aria-label="Note for the lead" placeholder="Note (optional), e.g. checked on gov.uk 20 Dec" value={it.note} maxLength={200} onChange={(e) => set(n, { note: e.target.value })} />
                  </div>
                  <div className="qe-money">
                    <select aria-label="Currency" value={it.currency} onChange={(e) => set(n, { currency: e.target.value })}>
                      {(currencies.includes(it.currency) ? currencies : [...currencies, it.currency]).map((c) => (
                        <option key={c}>{c}</option>
                      ))}
                    </select>
                    <input
                      aria-label="Amount"
                      type="number"
                      min={0}
                      step="any"
                      inputMode="decimal"
                      placeholder={templateMode ? "Fill per quote" : "Amount"}
                      value={it.amount ?? ""}
                      onChange={(e) => set(n, { amount: e.target.value === "" ? null : Number(e.target.value) })}
                    />
                    <span className="qe-npr">
                      {it.currency !== "NPR" && (inNpr != null ? `≈ NPR ${inNpr.toLocaleString("en-IN")}` : rate ? "" : "No rate set")}
                    </span>
                  </div>
                  <div className="qe-side">
                    {kind !== "discount" && (
                      <label className="check">
                        <input type="checkbox" checked={it.optional} onChange={(e) => set(n, { optional: e.target.checked })} /> Optional extra
                      </label>
                    )}
                    <div className="qe-btns">
                      <button type="button" className="btn btn-sm btn-light" aria-label="Move up" disabled={n === 0} onClick={() => move(n, -1)}>
                        ↑
                      </button>
                      <button type="button" className="btn btn-sm btn-light" aria-label="Move down" disabled={n === items.length - 1} onClick={() => move(n, 1)}>
                        ↓
                      </button>
                      <button type="button" className="btn btn-sm btn-light" aria-label="Remove line" onClick={() => onChange(items.filter((_, i) => i !== n))}>
                        Remove
                      </button>
                    </div>
                  </div>
                  {errors[`items.${n}`] && <span className="field-error qe-err">{errors[`items.${n}`]}</span>}
                </div>
              );
            })}
            <button type="button" className="link-btn" onClick={() => onChange([...items, blankLine(kind)])}>
              + Add {kind === "kansas" ? "a Kansas fee" : kind === "third_party" ? "a cost paid to others" : "a discount"}
            </button>
          </fieldset>
        );
      })}
    </div>
  );
}
