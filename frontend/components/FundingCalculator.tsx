"use client";

import { useMemo, useState } from "react";
import type { Tools } from "@/lib/content";
import { flagUrl } from "@/lib/site";

const gbp = new Intl.NumberFormat("en-GB", { style: "currency", currency: "GBP", maximumFractionDigits: 0 });
const aud = new Intl.NumberFormat("en-AU", { style: "currency", currency: "AUD", maximumFractionDigits: 0 });
const npr = new Intl.NumberFormat("en-IN", { maximumFractionDigits: 0 });
const day = (iso: string) => new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long", year: "numeric" }).format(new Date(iso + "T00:00:00"));

function num(v: string) {
  const n = Number(v.replace(/[^0-9.]/g, ""));
  return Number.isFinite(n) ? n : 0;
}

function Money({ value, fmt, rate }: { value: number; fmt: Intl.NumberFormat; rate: number }) {
  return (
    <>
      {fmt.format(value)}
      {rate > 0 && <small> ≈ Rs {npr.format(value * rate)}</small>}
    </>
  );
}

export default function FundingCalculator({ tools }: { tools: Tools }) {
  const [country, setCountry] = useState<"uk" | "au">("uk");
  // UK
  const [london, setLondon] = useState(false);
  const [months, setMonths] = useState("12");
  const [fee, setFee] = useState("");
  const [paid, setPaid] = useState("");
  // Australia
  const [auFee, setAuFee] = useState("");
  const [travel, setTravel] = useState("");
  const [partner, setPartner] = useState(false);
  const [children, setChildren] = useState("0");

  const uk = useMemo(() => {
    const m = Math.min(Math.max(1, Math.round(num(months))), tools.uk.maxMonths);
    const monthly = london ? tools.uk.londonMonthly : tools.uk.outsideMonthly;
    const feesOwed = Math.max(0, num(fee) - num(paid));
    const living = monthly * m;
    return { m, monthly, feesOwed, living, total: feesOwed + living };
  }, [london, months, fee, paid, tools.uk]);

  const au = useMemo(() => {
    const kids = Math.min(10, Math.max(0, Math.round(num(children))));
    const living = tools.au.living + (partner ? tools.au.partner : 0) + kids * tools.au.child;
    const total = living + num(auFee) + num(travel);
    return { kids, living, total };
  }, [auFee, travel, partner, children, tools.au]);

  return (
    <div className="calc">
      <div className="calc-tabs" role="tablist" aria-label="Country">
        {(
          [
            ["uk", "United Kingdom"],
            ["au", "Australia"],
          ] as const
        ).map(([k, label]) => (
          <button key={k} role="tab" aria-selected={country === k} className={country === k ? "active" : ""} onClick={() => setCountry(k)}>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={flagUrl(k === "uk" ? "gb" : "au")} alt="" width={22} height={16} /> {label}
          </button>
        ))}
      </div>

      {country === "uk" ? (
        <div className="calc-grid">
          <form className="calc-form" onSubmit={(e) => e.preventDefault()}>
            <fieldset>
              <legend>Where is your university?</legend>
              <label className="radio">
                <input type="radio" name="loc" checked={london} onChange={() => setLondon(true)} /> In London
              </label>
              <label className="radio">
                <input type="radio" name="loc" checked={!london} onChange={() => setLondon(false)} /> Outside London
              </label>
            </fieldset>
            <label>
              Course length in months
              <input inputMode="numeric" value={months} onChange={(e) => setMonths(e.target.value)} />
            </label>
            <label>
              First-year tuition fee (£)
              <input inputMode="decimal" value={fee} onChange={(e) => setFee(e.target.value)} placeholder="e.g. 15000" />
            </label>
            <label>
              Already paid to the university (£)
              <input inputMode="decimal" value={paid} onChange={(e) => setPaid(e.target.value)} placeholder="e.g. 5000" />
            </label>
          </form>
          <div className="calc-result" aria-live="polite">
            <span className="calc-label">You need to show</span>
            <strong className="calc-total">
              <Money value={uk.total} fmt={gbp} rate={tools.rates.gbp} />
            </strong>
            <dl>
              <div>
                <dt>Course fees still to pay</dt>
                <dd>{gbp.format(uk.feesOwed)}</dd>
              </div>
              <div>
                <dt>
                  Living costs: {uk.m} {uk.m === 1 ? "month" : "months"} × {gbp.format(uk.monthly)}
                </dt>
                <dd>{gbp.format(uk.living)}</dd>
              </div>
            </dl>
            <ul className="calc-notes">
              <li>Living costs are counted for up to {tools.uk.maxMonths} months.</li>
              <li>The money must stay in the account for at least {tools.uk.holdDays} days in a row before you apply.</li>
            </ul>
          </div>
        </div>
      ) : (
        <div className="calc-grid">
          <form className="calc-form" onSubmit={(e) => e.preventDefault()}>
            <label>
              First-year tuition fee (A$)
              <input inputMode="decimal" value={auFee} onChange={(e) => setAuFee(e.target.value)} placeholder="e.g. 35000" />
            </label>
            <label>
              Travel cost estimate (A$)
              <input inputMode="decimal" value={travel} onChange={(e) => setTravel(e.target.value)} placeholder="Your return airfare" />
            </label>
            <label className="check-inline">
              <input type="checkbox" checked={partner} onChange={(e) => setPartner(e.target.checked)} /> My partner is coming with me
            </label>
            <label>
              Children coming with you
              <input inputMode="numeric" value={children} onChange={(e) => setChildren(e.target.value)} />
            </label>
          </form>
          <div className="calc-result" aria-live="polite">
            <span className="calc-label">Estimated funds to show for the first year</span>
            <strong className="calc-total">
              <Money value={au.total} fmt={aud} rate={tools.rates.aud} />
            </strong>
            <dl>
              <div>
                <dt>Living costs (12 months)</dt>
                <dd>{aud.format(au.living)}</dd>
              </div>
              <div>
                <dt>Tuition</dt>
                <dd>{aud.format(num(auFee))}</dd>
              </div>
              <div>
                <dt>Travel</dt>
                <dd>{aud.format(num(travel))}</dd>
              </div>
            </dl>
            {!tools.au.verifiedOn && (
              <p className="calc-warn">
                Our team hasn&apos;t confirmed these Australian amounts yet. Check them on the Department of Home Affairs website before you apply.
              </p>
            )}
          </div>
        </div>
      )}

      <div className="calc-sources">
        {country === "uk" ? (
          <p>
            Figures from{" "}
            <a href={tools.uk.sourceUrl} target="_blank" rel="noopener noreferrer">
              GOV.UK
            </a>
            {tools.uk.verifiedOn && <>, last checked by our team on {day(tools.uk.verifiedOn)}</>}.
          </p>
        ) : (
          <p>
            Source:{" "}
            <a href={tools.au.sourceUrl} target="_blank" rel="noopener noreferrer">
              Department of Home Affairs
            </a>
            {tools.au.verifiedOn && <>, last checked by our team on {day(tools.au.verifiedOn)}</>}.
          </p>
        )}
        {(country === "uk" ? tools.rates.gbp : tools.rates.aud) > 0 && tools.rates.asOf && (
          <p>Rupee amounts use an exchange rate from {day(tools.rates.asOf)} and are approximate. Your bank&apos;s rate will differ.</p>
        )}
        <p>This calculator gives an estimate. The visa decision and exact rules are set by the government; ask a counsellor about your case.</p>
      </div>
    </div>
  );
}
