import type { Metadata } from "next";
import { pageMeta } from "@/lib/seo";
import Link from "next/link";
import Counter from "@/components/Counter";
import CtaBand from "@/components/CtaBand";
import RelatedLinks from "@/components/RelatedLinks";
import PageHero from "@/components/PageHero";
import Reveal from "@/components/Reveal";
import { getContent } from "@/lib/content";
import { processSteps } from "@/lib/site";

export async function generateMetadata(): Promise<Metadata> {
  const { home } = (await getContent()).settings;
  return pageMeta({
    title: `About Kansas Consulting | ${home.yearsExperience}+ Years Visa & Immigration Experience, Bhaktapur`,
    absolute: true,
    description: `Meet Kansas Study Consulting in Lokanthali, Bhaktapur: ${home.yearsExperience}+ years of visa and immigration experience, honest advice and a clear four-step process from first enquiry to visa.`,
    path: "/about",
  });
}

export default async function AboutPage() {
  const { about, home } = (await getContent()).settings;
  return (
    <>
      <PageHero path="/about" title="About Kansas Study Consulting" crumb="About Us" lead="Trusted guidance for students and families in Bhaktapur and across Nepal." />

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
              <strong>{home.yearsExperience}+</strong>
              <span>Years of experience in visa and immigration services</span>
            </div>
          </Reveal>
          <Reveal delay={0.1}>
            <span className="eyebrow">About us</span>
            <h2>{about.headline}</h2>
            {about.subheading && <p className="about-sub">{about.subheading}</p>}
            {about.description.split(/\n\s*\n/).map((para, i) => (
              <p className="lead" key={i}>
                {para}
              </p>
            ))}
            {about.highlights.length > 0 && (
              <ul className="check-list">
                {about.highlights.map((h) => (
                  <li key={h}>{h}</li>
                ))}
              </ul>
            )}
            <p>
              We help with study in the <Link href="/abroad">UK, USA, Australia, Canada and India</Link> and with every step of your{" "}
              <Link href="/visa">student visa</Link>.
            </p>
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
        <div className="container stats" style={{ gridTemplateColumns: "repeat(auto-fit, minmax(200px, 1fr))" }}>
          <Reveal className="stat card">
            <Counter to={home.yearsExperience} suffix="+" />
            <span>Years of experience</span>
          </Reveal>
          {home.stats.slice(0, 3).map((s, i) => (
            <Reveal key={s.label} className="stat card" delay={0.1 * (i + 1)}>
              <Counter to={s.value} suffix={s.suffix} />
              <span>{s.label}</span>
            </Reveal>
          ))}
        </div>
      </section>

      <RelatedLinks current="/about" />
      <CtaBand />
    </>
  );
}
