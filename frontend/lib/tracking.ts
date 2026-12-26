// Where a visitor came from, remembered for the browser tab ("first touch") and
// sent with any form they submit. sessionStorage only: no cookie, nothing sent
// unless they submit a form.

export type Tracking = {
  campaign: string;
  utmSource: string;
  utmMedium: string;
  utmCampaign: string;
  referrer: string;
  landing: string;
  channel: string;
};

const KEY = "kansas-first-touch";

const empty: Tracking = { campaign: "", utmSource: "", utmMedium: "", utmCampaign: "", referrer: "", landing: "", channel: "" };

function fromUrl(): Tracking {
  const q = new URLSearchParams(window.location.search);
  let referrer = "";
  try {
    const host = document.referrer ? new URL(document.referrer).hostname : "";
    if (host && host !== window.location.hostname) referrer = host;
  } catch {}
  return {
    campaign: q.get("src") ?? q.get("source") ?? "",
    utmSource: q.get("utm_source") ?? "",
    utmMedium: q.get("utm_medium") ?? "",
    utmCampaign: q.get("utm_campaign") ?? "",
    referrer,
    landing: window.location.pathname.startsWith("/q/") ? "/q/(quote)" : window.location.pathname,
    channel: q.get("ch") ?? "",
  };
}

/** Remembers the first page of this tab's visit. Call on every page view; only the first one counts. */
export function captureFirstTouch() {
  try {
    if (!sessionStorage.getItem(KEY)) sessionStorage.setItem(KEY, JSON.stringify(fromUrl()));
  } catch {}
}

/** Tracking to send with a form: the first touch, with tags on the current URL taking priority. */
export function getTracking(channel?: string): Tracking {
  let first = empty;
  try {
    first = { ...empty, ...JSON.parse(sessionStorage.getItem(KEY) ?? "{}") };
  } catch {}
  const now = typeof window === "undefined" ? empty : fromUrl();
  const tagged = now.campaign || now.utmSource;
  return {
    ...(tagged ? { ...now, referrer: now.referrer || first.referrer, landing: first.landing || now.landing } : first),
    channel: now.channel || channel || first.channel,
  };
}
