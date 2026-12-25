"use client";

import { useEffect } from "react";
import { captureFirstTouch } from "@/lib/tracking";

/** Tells the page around the iframe how tall the form is (see public/embed.js). */
export default function EmbedResizer({ slug }: { slug: string }) {
  useEffect(() => {
    captureFirstTouch();
    if (window.parent === window) return;
    // Measure the content, not the page: the page is never shorter than the
    // iframe, so it could only grow (and stay tall after the thank-you message).
    const box = document.querySelector<HTMLElement>(".lf-embed-wrap");
    if (!box) return;
    let last = 0;
    const send = () => {
      const h = Math.ceil(box.getBoundingClientRect().height) + 2;
      if (h === last) return;
      last = h;
      window.parent.postMessage({ type: "kansas-form-height", slug, height: h }, "*");
    };
    send();
    const ro = new ResizeObserver(send);
    ro.observe(box);
    return () => ro.disconnect();
  }, [slug]);
  return null;
}
