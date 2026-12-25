"use client";

import { useEffect } from "react";
import { captureFirstTouch } from "@/lib/tracking";

/** Tells the page around the iframe how tall the form is (see public/embed.js). */
export default function EmbedResizer({ slug }: { slug: string }) {
  useEffect(() => {
    captureFirstTouch();
    if (window.parent === window) return;
    let last = 0;
    const send = () => {
      const h = Math.ceil(document.documentElement.scrollHeight);
      if (h === last) return;
      last = h;
      window.parent.postMessage({ type: "kansas-form-height", slug, height: h }, "*");
    };
    send();
    const ro = new ResizeObserver(send);
    ro.observe(document.body);
    return () => ro.disconnect();
  }, [slug]);
  return null;
}
