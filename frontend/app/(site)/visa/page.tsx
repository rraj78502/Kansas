import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";
import EnquiryForm from "@/components/EnquiryForm";
import Icon, { type IconName } from "@/components/Icon";
import RelatedLinks from "@/components/RelatedLinks";
import PageHero from "@/components/PageHero";
import Reveal from "@/components/Reveal";
import { getContent } from "@/lib/content";
import JsonLd from "@/components/JsonLd";
import { faqGraph, pageMeta } from "@/lib/seo";
import { visaFaqs, visaHighlights, visaTypes } from "@/lib/site";

const prepare: [string, string][] = [
  ["Be truthful and consistent.", "Your forms, documents and interview answers should tell the same story: names, dates, course and money."],
  ["Follow the official instructions.", "Rules change. We work from the immigration authority's current guidance, and so should you."],
  ["Start early.", "Leave time for documents, payments, appointments and any request for more information."],
  ["Keep copies.", "Save every form, receipt, letter and email, on paper and online."],
  ["Nobody can guarantee a visa.", "The decision belongs to the visa office alone. Be wary of anyone who promises one."],
];
const mistakes: [string, string, [string, string] | null][] = [
  ["Starting too late.", "Appointments and bank statements need weeks, not days.", null],
  ["Missing documents.", "Check every item before you submit.", ["/tools/document-checklist", "Document checklist"]],
  ["Details that don't match.", "A different spelling or date between documents raises questions.", null],
  ["Unclear bank statements.", "Wrong account holder, a short holding period, or an amount that dips below the minimum.", ["/tools/funding-calculator", "Funding calculator"]],
  ["Missed appointments.", "Note the date, time and place, and what to bring.", null],
  ["Learned-by-heart answers.", "Officers notice. Know your plans and say them in your own words.", ["/account/practice", "Interview practice"]],
];

export const metadata: Metadata = pageMeta({
  title: "Student Visa Assistance Nepal | UK, USA, Australia, Canada Visa Help",
  absolute: true,
  description:
    "Student visa help in Nepal for the UK, USA, Australia and Canada: documents, funds, mock interviews and application support. Free first consultation in Bhaktapur.",
  path: "/visa",
});

const visaIcons: Record<string, IconName> = { student: "graduation", business: "briefcase", working: "tool", job: "badge" };
const highlightIcons: IconName[] = ["users", "zap", "shield", "wallet"];

export default async function VisaPage() {
  const siteContent = await getContent();
  const { payments } = siteContent.settings;
  return (
    <>
      <PageHero
        path="/visa"
        title="Visa Assistance in Nepal"
        crumb="Visa"
        lead="Expert help with every kind of visa, from your first question to the stamp in your passport."
      />

      <section className="section">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">Visa types</span>
            <h2>Which visa do you need?</h2>
          </Reveal>
          <div className="grid grid-4">
            {visaTypes.map((v, i) => (
              <Reveal key={v.slug} as="article" className="card visa-card" delay={i * 0.08}>
                <div className="icon-box">
                  <Icon name={visaIcons[v.slug]} />
                </div>
                <h3>{v.title}</h3>
                <p>{v.text}</p>
                <Link href={`/visa?visa=${encodeURIComponent(v.title)}#enquiry`} className="btn btn-ghost" scroll={false}>
                  Free enquiry
                </Link>
              </Reveal>
            ))}
          </div>
        </div>
      </section>

      <section className="section section-soft">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">Visa working process</span>
            <h2>Why students trust our visa team</h2>
          </Reveal>
          <div className="grid grid-4">
            {visaHighlights.map((h, i) => (
              <Reveal key={h.title} className="card" delay={i * 0.08}>
                <div className="icon-box">
                  <Icon name={highlightIcons[i]} />
                </div>
                <h3>
                  {String(i + 1).padStart(2, "0")}. {h.title}
                </h3>
                <p>{h.text}</p>
              </Reveal>
            ))}
          </div>
        </div>
      </section>

      <section className="section">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">Before you apply</span>
            <h2>Prepare honestly, prepare early</h2>
          </Reveal>
          <div className="grid grid-2 vg-grid">
            <Reveal className="card vg-card">
              <h3>Prepare responsibly</h3>
              <ul className="vg-list">
                {prepare.map(([t, d]) => (
                  <li key={t}>
                    <strong>{t}</strong> {d}
                  </li>
                ))}
              </ul>
            </Reveal>
            <Reveal className="card vg-card" delay={0.08}>
              <h3>Mistakes we see most often</h3>
              <ul className="vg-list">
                {mistakes.map(([t, d, link]) => (
                  <li key={t}>
                    <strong>{t}</strong> {d}
                    {link && (
                      <>
                        {" "}
                        <Link href={link[0]}>{link[1]}</Link>
                      </>
                    )}
                  </li>
                ))}
              </ul>
            </Reveal>
          </div>
        </div>
      </section>

      <section className="section" id="faq">
        <div className="container faq-wrap">
          <Reveal className="section-head">
            <span className="eyebrow">Questions</span>
            <h2>Student visa questions, answered</h2>
            <p>
              Can&apos;t see your question? <Link href="/counsellor">Ask our assistant</Link>, read our <Link href="/guides">guides</Link> or{" "}
              <Link href="#enquiry">send us a free enquiry</Link>.
            </p>
          </Reveal>
          <div className="faq-list">
            {visaFaqs.map((f) => (
              <details key={f.q} className="faq-item">
                <summary>
                  <h3>{f.q}</h3>
                </summary>
                <p>
                  {f.a}
                  {f.link && (
                    <>
                      {" "}
                      <Link href={f.link.href} className="faq-link">
                        {f.link.label} <Icon name="arrow" size={14} />
                      </Link>
                    </>
                  )}
                </p>
              </details>
            ))}
          </div>
        </div>
        <JsonLd data={faqGraph(visaFaqs.map((f) => ({ q: f.q, a: f.a })))} />
      </section>

      <section className="section section-soft" id="enquiry">
        <div className="container split" style={{ alignItems: "start" }}>
          <Reveal>
            <span className="eyebrow">Free Visa Enquiry</span>
            <h2>Ask us anything about your visa, free of charge</h2>
            <p className="lead">
              Share a few details and a visa counsellor will get back to you, usually within one working day.
            </p>
            <ul className="check-list">
              <li>No fees for the first consultation</li>
              <li>Clear document checklist for your visa type</li>
              {payments.length > 0 && <li>Payments accepted via {payments.join(", ").replace(/, ([^,]*)$/, " and $1")}</li>}
            </ul>
          </Reveal>
          <Reveal className="form-card" delay={0.1}>
            <Suspense>
              <EnquiryForm source="visa" submitLabel="Send Free Enquiry" services={siteContent.services} />
            </Suspense>
          </Reveal>
        </div>
      </section>
      <RelatedLinks current="/visa" />
    </>
  );
}
