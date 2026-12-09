import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";
import EnquiryForm from "@/components/EnquiryForm";
import Icon, { type IconName } from "@/components/Icon";
import PageHero from "@/components/PageHero";
import Reveal from "@/components/Reveal";
import { getContent } from "@/lib/content";
import { visaHighlights, visaTypes } from "@/lib/site";

export const metadata: Metadata = {
  title: "Visa Services",
  description:
    "Student, business, working and job visa support with direct interview preparation, faster processing and cost-effective fees. Make a free visa enquiry today.",
  alternates: { canonical: "/visa" },
};

const visaIcons: Record<string, IconName> = { student: "graduation", business: "briefcase", working: "tool", job: "badge" };
const highlightIcons: IconName[] = ["users", "zap", "shield", "wallet"];

export default async function VisaPage() {
  const { payments } = (await getContent()).settings;
  return (
    <>
      <PageHero
        title="Visa Services"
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

      <section className="section" id="enquiry">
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
              <EnquiryForm source="visa" submitLabel="Send Free Enquiry" />
            </Suspense>
          </Reveal>
        </div>
      </section>
    </>
  );
}
