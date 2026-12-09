/** Cookie consent for visitor analytics, kept in localStorage. */
export const CONSENT_KEY = "kansas-consent";
export const CONSENT_EVENT = "kansas-consent";
export type Consent = "accepted" | "declined";

export function getConsent(): Consent | null {
  try {
    const v = localStorage.getItem(CONSENT_KEY);
    return v === "accepted" || v === "declined" ? v : null;
  } catch {
    return null;
  }
}

export function setConsent(v: Consent) {
  try {
    localStorage.setItem(CONSENT_KEY, v);
  } catch {}
  window.dispatchEvent(new CustomEvent(CONSENT_EVENT, { detail: v }));
}

/** Browser-level "Do Not Track" or Global Privacy Control. */
export function doNotTrack() {
  const n = navigator as Navigator & { globalPrivacyControl?: boolean; msDoNotTrack?: string };
  const w = window as Window & { doNotTrack?: string };
  return n.doNotTrack === "1" || w.doNotTrack === "1" || n.msDoNotTrack === "1" || n.globalPrivacyControl === true;
}

/** Whether the cookie banner still needs an answer (never asked when Do Not Track is on). */
export function consentPending() {
  return !doNotTrack() && getConsent() === null;
}
