// What a quote link shows. Mirrors publicQuote in backend/internal/api/quotations.go.

export type PublicQuoteItem = {
  kind: "kansas" | "third_party" | "discount";
  label: string;
  paidTo: string;
  note: string;
  currency: string;
  amount: number;
  npr: number;
  optional: boolean;
};

export type PublicQuote = {
  token: string;
  title: string;
  university: string;
  intake: string | null;
  intro: string;
  terms: string;
  status: "open" | "accepted" | "declined" | "expired" | "withdrawn";
  validUntil: string | null;
  ratesOn: string | null;
  rates: Record<string, number> | null;
  items: PublicQuoteItem[];
  totalNpr: number | null;
  optionalNpr: number | null;
  response: "" | "accepted" | "declined" | "question";
  sentAt: string | null;
};

export type QuotePage = {
  quote: PublicQuote;
  others: PublicQuote[];
  firstName: string;
  counsellor: string;
  contact: { whatsapp?: string; whatsappLink?: string; phone?: string };
  preview: boolean;
};

const nf = new Intl.NumberFormat("en-IN");
const money = new Intl.NumberFormat("en-US", { maximumFractionDigits: 2 });

/** "NPR 28,50,000" in the Nepali grouping, plus "(28.5 lakh)" for big numbers. */
export function npr(n: number) {
  const base = `NPR ${nf.format(Math.round(n))}`;
  return n >= 100000 ? `${base} (${(n / 100000).toLocaleString("en-US", { maximumFractionDigits: 1 })} lakh)` : base;
}
export const nprShort = (n: number) => `NPR ${nf.format(Math.round(n))}`;
export const amount = (currency: string, v: number) => (currency === "NPR" ? nprShort(v) : `${currency} ${money.format(v)}`);

const dayFmt = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
export const longDay = (d: string | null | undefined) => (d ? dayFmt.format(new Date(`${d}T00:00:00Z`)) : "");
const monthFmt = new Intl.DateTimeFormat("en-GB", { month: "long", year: "numeric", timeZone: "UTC" });
export const longMonth = (ym: string | null | undefined) => (ym ? monthFmt.format(new Date(`${ym}-01T00:00:00Z`)) : "");
