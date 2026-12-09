import type { Metadata } from "next";
import Link from "next/link";
import Counter from "@/components/Counter";
import CtaBand from "@/components/CtaBand";
import PageHero from "@/components/PageHero";
import Reveal from "@/components/Reveal";
import { processSteps } from "@/lib/site";

export const metadata: Metadata = {
  title: "About Us",
  description:
    "Kansas Study Consulting brings 25+ years of experience in visa and immigration services. Learn about our team and our simple four-step visa process.",
  alternates: { canonical: "/about" },
};

export default function AboutPage() {
  return (
    <>
      <PageHero title="About Us" crumb="About Us" lead="Trusted guidance for students and families in Bhaktapur and across Nepal." />

      <section className="section">
        <div className="container split">
          <Reveal className="media-frame">
            <svg viewBox="0 0 200 160" fill="none" aria-hidden="true">
              <rect x="30" y="40" width="140" height="100" rx="6" fill="rgba(255,255,255,0.18)" stroke="#fff" strokeWidth="3" />
              <path d="M20 44 100 10l80 34" stroke="#fff" strokeWidth="3" strokeLinejoin="round" />
              <rect x="85" y="95" width="30" height="45" fill="#fff" />
              <rect x="45" y="60" width="26" height="22" rx="3" fill="#fff" opacity=".85" />
              <rect x="129" y="60" width="26" height="22" rx="3" fill="#fff" opacity=".85" />
            </svg>
            <div className="experience">
              <strong>25+</strong>
              <span>Years of experience in visa and immigration services</span>
            </div>
          </Reveal>
          <Reveal delay={0.1}>
            <span className="eyebrow">We make a difference</span>
            <h2>WE MAKE A DIFFERENCE</h2>
            <h3 style={{ color: "var(--primary)", fontWeight: 700 }}>Welcome to immigration Advisory services</h3>
            <p className="lead">
              We help investors and entrepreneurs secure citizenship in major nations with our top immigration programs.
              We have a decade of experience assisting requirements.
            </p>
            <ul className="check-list">
              <li>25+ Years of experience in visa and immigration services</li>
              <li>Free, honest counselling for every student</li>
              <li>Support from application to arrival</li>
            </ul>
            <Link href="/contact#enquiry" className="btn btn-primary">
              Talk to a counsellor
            </Link>
          </Reveal>
        </div>
      </section>

      <section className="section section-soft">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">Our process</span>
            <h2>How we get you there</h2>
            <p>A clear, four-step process so you always know what happens next.</p>
          </Reveal>
          <div className="steps">
            {processSteps.map((s, i) => (
              <Reveal key={s.title} className="step" delay={i * 0.1}>
                <div className="step-num" />
                <h3>{s.title}</h3>
                <p>{s.text}</p>
              </Reveal>
            ))}
          </div>
        </div>
      </section>

      <section className="section">
        <div className="container stats" style={{ gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))" }}>
          <Reveal className="stat card">
            <Counter to={25} suffix="+" />
            <span>Years of experience</span>
          </Reveal>
          <Reveal className="stat card" delay={0.1}>
            <Counter to={200} suffix="+" />
            <span>Real Agents</span>
          </Reveal>
        </div>
      </section>

      <CtaBand />
    </>
  );
}
