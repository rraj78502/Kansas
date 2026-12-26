// Shared by the portal, the admin and the public pre-departure page.

export const sectionLabels: Record<string, string> = {
  documents: "Documents",
  travel: "Travel",
  money: "Money",
  health: "Health and insurance",
  packing: "Packing",
  arrival: "After you land",
};
export const sectionOrder = ["documents", "travel", "money", "health", "packing", "arrival"] as const;

export const guideLabels: Record<string, string> = {
  weather: "Weather and clothing",
  transport: "Getting around",
  emergency: "Emergency numbers",
  healthcare: "Healthcare and insurance",
  work: "Working while you study",
  money_sim: "Banking and phone",
};
export const guideOrder = ["weather", "transport", "emergency", "healthcare", "work", "money_sim"] as const;

export const pickupLabels: Record<string, string> = {
  "": "Not decided yet",
  university: "University pickup booked",
  arranged: "Friend or family meeting me",
  self: "Making my own way",
  not_needed: "Not needed",
};

// Timeline groups, by days relative to the flight.
export const phases = [
  { key: "early", label: "8 weeks or more before", test: (d: number) => d <= -56 },
  { key: "month", label: "4 to 8 weeks before", test: (d: number) => d > -56 && d <= -28 },
  { key: "weeks", label: "The last 4 weeks", test: (d: number) => d > -28 && d < 0 },
  { key: "day", label: "Travel day", test: (d: number) => d === 0 },
  { key: "after", label: "After you land", test: (d: number) => d > 0 },
] as const;
export const phaseOf = (dueDays: number | null) => (dueDays == null ? "any" : phases.find((p) => p.test(dueDays))?.key ?? "any");

// Nepal's date today as YYYY-MM-DD.
export function nepalToday(): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kathmandu" }).format(new Date());
}
export function daysBetween(from: string, to: string): number {
  return Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86400000);
}
// "in 23 days", "tomorrow", "today", "3 days ago"
export function countdown(date: string | null): string {
  if (!date) return "";
  const n = daysBetween(nepalToday(), date);
  if (n === 0) return "today";
  if (n === 1) return "tomorrow";
  if (n === -1) return "yesterday";
  return n > 0 ? `in ${n} days` : `${-n} days ago`;
}
// A guide section counts as stale after 12 months.
export const isStale = (checkedOn: string | null) => !checkedOn || daysBetween(checkedOn, nepalToday()) > 365;

export const shortDay = (d: string | null) =>
  d ? new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" }).format(new Date(`${d}T00:00:00Z`)) : "";
