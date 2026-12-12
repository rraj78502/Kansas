"use client";

import { useState } from "react";
import Icon from "./Icon";

/** Share a page on Facebook, WhatsApp or Viber, or copy its link. */
export default function ShareButtons({ url, title }: { url: string; title: string }) {
  const [copied, setCopied] = useState(false);
  const u = encodeURIComponent(url);
  const text = encodeURIComponent(`${title} ${url}`);
  const links = [
    { name: "Facebook", icon: "facebook" as const, href: `https://www.facebook.com/sharer/sharer.php?u=${u}`, cls: "fb" },
    { name: "WhatsApp", icon: "whatsapp" as const, href: `https://wa.me/?text=${text}`, cls: "wa" },
    { name: "Viber", icon: "viber" as const, href: `viber://forward?text=${text}`, cls: "vb" },
  ];
  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {}
  }
  return (
    <div className="share" role="group" aria-label="Share this page">
      <span className="share-label">
        <Icon name="share" size={16} /> Share
      </span>
      {links.map((l) => (
        <a key={l.name} className={`share-btn ${l.cls}`} href={l.href} target="_blank" rel="noopener noreferrer" aria-label={`Share on ${l.name}`}>
          <Icon name={l.icon} size={18} />
          <span>{l.name}</span>
        </a>
      ))}
      <button type="button" className="share-btn copy" onClick={copy} aria-label="Copy link">
        <Icon name={copied ? "check" : "link"} size={18} />
        <span aria-live="polite">{copied ? "Copied" : "Copy link"}</span>
      </button>
    </div>
  );
}
