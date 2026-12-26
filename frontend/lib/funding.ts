import type { Tools } from "@/lib/content";

// The funding sums, shared by the public calculator, the staff visa panel and
// the student's visa page so they always agree. Figures come from the Tools
// settings (admin-editable, with their official sources); nothing is hard-coded here.

export type FundsInput = {
  scheme: "" | "uk" | "au";
  london: boolean;
  months: number;
  fee: number;
  paid: number;
  auFee: number;
  travel: number;
  partner: boolean;
  children: number;
};

export const emptyFunds: FundsInput = { scheme: "", london: false, months: 9, fee: 0, paid: 0, auFee: 0, travel: 0, partner: false, children: 0 };

export function ukFunds(t: Tools["uk"], f: Pick<FundsInput, "london" | "months" | "fee" | "paid">) {
  const m = Math.min(Math.max(1, Math.round(f.months || 0)), t.maxMonths);
  const monthly = f.london ? t.londonMonthly : t.outsideMonthly;
  const feesOwed = Math.max(0, (f.fee || 0) - (f.paid || 0));
  const living = monthly * m;
  return { m, monthly, feesOwed, living, total: feesOwed + living };
}

export function auFunds(t: Tools["au"], f: Pick<FundsInput, "auFee" | "travel" | "partner" | "children">) {
  const kids = Math.min(10, Math.max(0, Math.round(f.children || 0)));
  const living = t.living + (f.partner ? t.partner : 0) + kids * t.child;
  return { kids, living, total: living + (f.auFee || 0) + (f.travel || 0) };
}

export type FundsSummary = { currency: "GBP" | "AUD"; total: number; lines: [string, number][]; sourceUrl: string };

export function fundsSummary(tools: Tools, f: FundsInput): FundsSummary | null {
  if (f.scheme === "uk") {
    const r = ukFunds(tools.uk, f);
    return {
      currency: "GBP",
      total: r.total,
      lines: [
        ["Course fees still to pay", r.feesOwed],
        [`Living costs: ${r.m} months × ${money("GBP", r.monthly)}${f.london ? " (London)" : ""}`, r.living],
      ],
      sourceUrl: tools.uk.sourceUrl,
    };
  }
  if (f.scheme === "au") {
    const r = auFunds(tools.au, f);
    return {
      currency: "AUD",
      total: r.total,
      lines: [
        ["Living costs for 12 months" + (f.partner ? ", partner" : "") + (r.kids ? `, ${r.kids} ${r.kids === 1 ? "child" : "children"}` : ""), r.living],
        ["First year's course fees", f.auFee || 0],
        ["Travel", f.travel || 0],
      ],
      sourceUrl: tools.au.sourceUrl,
    };
  }
  return null;
}

const fmt = {
  GBP: new Intl.NumberFormat("en-GB", { style: "currency", currency: "GBP", maximumFractionDigits: 0 }),
  AUD: new Intl.NumberFormat("en-AU", { style: "currency", currency: "AUD", maximumFractionDigits: 0 }),
};
export const money = (c: "GBP" | "AUD", n: number) => fmt[c].format(n);
export const npr = (n: number) => "Rs " + new Intl.NumberFormat("en-IN", { maximumFractionDigits: 0 }).format(n);

// UK: the money must be held for holdDays in a row, and that period must end
// within 31 days of the visa application (GOV.UK, Student visa: money).
export const ukStatementMaxAgeDays = 31;

function addDays(iso: string, n: number) {
  const d = new Date(iso + "T00:00:00Z");
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

/** For a planned application date: the earliest the holding period may end, and one example period that fits. */
export function ukStatementWindow(applyOn: string, holdDays: number) {
  return { earliestEnd: addDays(applyOn, -ukStatementMaxAgeDays), from: addDays(applyOn, -holdDays), to: addDays(applyOn, -1) };
}
