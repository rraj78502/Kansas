// Shared helpers for blog pages.
export const blogDate = (iso: string | null | undefined) =>
  iso ? new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "Asia/Kathmandu" }) : "";

export const tagLabel = (t: string) => t.replace(/-/g, " ").replace(/\b(uk|usa|sop|ielts|pte|pr|gs)\b/gi, (m) => m.toUpperCase());
