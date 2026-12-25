"use client";

import { useEffect, useState } from "react";
import Icon from "@/components/Icon";
import { cleanTag, formUrl, type LeadForm } from "@/lib/forms";
import { siteUrl } from "@/lib/site";

const sources = ["facebook", "instagram", "tiktok", "whatsapp", "youtube", "seminar", "brochure", "partner"];

function CopyButton({ text, label }: { text: string; label: string }) {
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      className="btn btn-light btn-sm"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(text);
          setDone(true);
          setTimeout(() => setDone(false), 1800);
        } catch {}
      }}
    >
      <Icon name={done ? "check" : "link"} size={14} /> {done ? "Copied" : label}
    </button>
  );
}

/** Link builder, QR code and embed code for one form. */
export default function SharePanel({ form }: { form: LeadForm }) {
  const [src, setSrc] = useState(form.defaultSource);
  const [qr, setQr] = useState<{ png: string; svg: string } | null>(null);
  const tag = cleanTag(src);
  const link = formUrl(siteUrl, form.slug, tag);
  const qrLink = formUrl(siteUrl, form.slug, tag, "qr");
  const embedSrc = `${siteUrl}/embed/f/${form.slug}${tag ? `?src=${encodeURIComponent(tag)}` : ""}`;
  const embed = `<iframe src="${embedSrc}" title="${form.title.replace(/"/g, "&quot;")}" style="width:100%;max-width:640px;border:0;min-height:560px" loading="lazy"></iframe>\n<script src="${siteUrl}/embed.js" async></script>`;
  const fileBase = `kansas-${form.slug}${tag ? `-${tag}` : ""}`;

  useEffect(() => {
    let cancelled = false;
    import("qrcode").then(async (QR) => {
      const opts = { margin: 2, errorCorrectionLevel: "M" as const, color: { dark: "#0b1f33", light: "#ffffff" } };
      const [png, svg] = await Promise.all([QR.toDataURL(qrLink, { ...opts, width: 1024 }), QR.toString(qrLink, { ...opts, type: "svg" })]);
      if (!cancelled) setQr({ png, svg: `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}` });
    });
    return () => {
      cancelled = true;
    };
  }, [qrLink]);

  return (
    <section className="panel lf-share">
      <h2>Share</h2>
      {!form.active && <div className="alert alert-warn">This form is off. Turn it on before sharing, or visitors will see &ldquo;not found&rdquo;.</div>}

      <div className="field">
        <label htmlFor="lf-share-src">Where will you share it?</label>
        <div className="lf-src-chips">
          <button type="button" className={`chip${tag === "" ? " active" : ""}`} onClick={() => setSrc("")}>
            No tag
          </button>
          {sources.map((s) => (
            <button key={s} type="button" className={`chip${tag === s ? " active" : ""}`} onClick={() => setSrc(s)}>
              {s[0].toUpperCase() + s.slice(1)}
            </button>
          ))}
        </div>
        <input id="lf-share-src" value={src} maxLength={80} placeholder="or type your own, e.g. seminar-bhaktapur-jan" onChange={(e) => setSrc(e.target.value)} />
        <p className="lf-help">Leads from this link are tagged &ldquo;{tag || form.defaultSource || "no tag"}&rdquo; in Enquiries.</p>
      </div>

      <h3>Link</h3>
      <div className="lf-copy">
        <code>{link}</code>
        <CopyButton text={link} label="Copy link" />
      </div>

      <h3>QR code</h3>
      <div className="lf-qr">
        {qr ? <img src={qr.png} alt={`QR code for ${link}`} width={168} height={168} /> : <div className="lf-qr-wait">Making QR code…</div>}
        <div>
          <p className="lf-help">For brochures, banners and business cards. Scans are counted as &ldquo;QR&rdquo;.</p>
          <div className="row-actions">
            <a className={`btn btn-light btn-sm${qr ? "" : " disabled"}`} href={qr?.png} download={`${fileBase}.png`} aria-disabled={!qr}>
              <Icon name="download" size={14} /> PNG
            </a>
            <a className={`btn btn-light btn-sm${qr ? "" : " disabled"}`} href={qr?.svg} download={`${fileBase}.svg`} aria-disabled={!qr}>
              <Icon name="download" size={14} /> SVG (print)
            </a>
          </div>
        </div>
      </div>

      <h3>Embed on another website</h3>
      <textarea className="lf-embed-code" readOnly rows={4} value={embed} onFocus={(e) => e.target.select()} aria-label="Embed code" />
      <CopyButton text={embed} label="Copy embed code" />
    </section>
  );
}
