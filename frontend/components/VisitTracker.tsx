"use client";

import { usePathname } from "next/navigation";
import { useEffect, useRef } from "react";
import { CONSENT_EVENT, doNotTrack, getConsent } from "@/lib/consent";
import { captureFirstTouch } from "@/lib/tracking";

const ENTRY_KEY = "kansas-entry-sent"; // per tab: only the first page carries the referrer

function send(path: string) {
  let entry = false;
  try {
    entry = !sessionStorage.getItem(ENTRY_KEY);
    sessionStorage.setItem(ENTRY_KEY, "1");
  } catch {}
  fetch("/api/track", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ path, entry, referrer: entry ? document.referrer : "" }),
    keepalive: true,
  }).catch(() => {});
}

/** Logs page views for the admin analytics, only with consent and never with Do Not Track. */
export default function VisitTracker() {
  const pathname = usePathname();
  const last = useRef("");

  useEffect(() => {
    // Not analytics: kept in this tab only and sent just with a form the visitor submits.
    captureFirstTouch();
    const track = () => {
      if (doNotTrack() || getConsent() !== "accepted" || last.current === pathname) return;
      last.current = pathname;
      // Quote links are private: count the visit without the token.
      send(pathname.startsWith("/q/") ? "/q/(quote)" : pathname);
    };
    track();
    window.addEventListener(CONSENT_EVENT, track);
    return () => window.removeEventListener(CONSENT_EVENT, track);
  }, [pathname]);

  return null;
}
