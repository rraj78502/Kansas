import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import Counter from "@/components/Counter";
import CtaBand from "@/components/CtaBand";
import Icon from "@/components/Icon";
import RelatedLinks from "@/components/RelatedLinks";
import Reveal from "@/components/Reveal";
import SearchForm from "@/components/SearchForm";
import Testimonials from "@/components/Testimonials";
import { getContent } from "@/lib/content";
import JsonLd from "@/components/JsonLd";
import { pageMeta, reviewsGraph } from "@/lib/seo";
import { countries, flagUrl, processSteps } from "@/lib/site";

export const metadata: Metadata = pageMeta({
  title: "Kansas Study Consulting | Study Abroad from Nepal - UK, USA, Australia, Canada",
  absolute: true,
  description:
    "Free study abroad counselling in Lokanthali, Bhaktapur. We help Nepali students choose a course and get a student visa for the UK, USA, Australia and Canada.",
  path: "/",
});

export default async function HomePage() {
  const { settings, students } = await getContent();
  const { home } = settings;
  const studentCountries = new Set(students.map((s) => s.country)).size;
  return (
    <>
      <section className="hero">
        <div className="container hero-grid">
          <div>
            {home.heroEyebrow && <span className="eyebrow">{home.heroEyebrow}</span>}
            <h1>
              {home.heroTitle} {home.heroHighlight && <span className="hl">{home.heroHighlight}</span>}
            </h1>
            {home.heroLead && <p className="hero-lead">{home.heroLead}</p>}
            <SearchForm />
          </div>
          <div className="hero-visual" aria-hidden="true">
            <div className="hero-card">
              <HeroIllustration />
            </div>
            <div className="float-badge b1">
              <span className="ico">🎓</span>
              <div>
                Visa Granted
                <small>
                  Students in {studentCountries || countries.length} countries
                </small>
              </div>
            </div>
            <div className="float-badge b2">
              <span className="ico">✈️</span>
              <div>
                {home.yearsExperience}+ Years
                <small>Visa &amp; immigration experience</small>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section className="section" style={{ paddingBlock: "3.5rem" }}>
        <div className="container stats">
          <Reveal className="stat">
            <Counter to={home.yearsExperience} suffix="+" />
            <span>Years of experience</span>
          </Reveal>
          <Reveal className="stat" delay={0.1}>
            <Counter to={home.agents} suffix="+" />
            <span>Real agents</span>
          </Reveal>
          <Reveal className="stat" delay={0.2}>
            <Counter to={countries.length} />
            <span>Study destinations</span>
          </Reveal>
        </div>
      </section>

      <section className="section section-soft">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">Destinations</span>
            <h2>Where would you like to study?</h2>
            <p>We help you choose the country, course and university that fit your goals and budget.</p>
          </Reveal>
          <div className="grid grid-3">
            {countries.map((c, i) => (
              <Reveal key={c.code} as="article" className="card country-card" delay={(i % 3) * 0.08}>
                <div className="country-flag">
                  <Image src={flagUrl(c.code, 640)} alt={`Flag of ${c.name}`} fill sizes="(max-width: 640px) 100vw, 33vw" />
                </div>
                <div className="country-body">
                  <h3>Study in {c.name}</h3>
                  <p>{c.intro}</p>
                  <Link href={`/abroad#${c.code}`} className="btn btn-ghost" style={{ marginTop: "1.2rem" }}>
                    Learn more
                  </Link>
                </div>
              </Reveal>
            ))}
          </div>
        </div>
      </section>

      {students.length > 0 && (
      <section className="section" id="testimonials">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">VISA Granted</span>
            <h2>See What Our Students Say</h2>
            <p>Real Kansas students who received their visas and are now studying abroad.</p>
          </Reveal>
          <Testimonials students={students} />
          <JsonLd data={reviewsGraph(students)} />
        </div>
      </section>
      )}

      <section className="section section-soft">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">How it works</span>
            <h2>Four simple steps to your visa</h2>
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
          <div style={{ textAlign: "center", marginTop: "2.5rem" }}>
            <Link href="/about" className="btn btn-ghost">
              <Icon name="globe" size={18} /> More about us
            </Link>{" "}
            <Link href="/visa#faq" className="btn btn-ghost">
              <Icon name="shield" size={18} /> Student visa questions
            </Link>
          </div>
        </div>
      </section>

      <RelatedLinks current="/" />
      <CtaBand />
    </>
  );
}

function HeroIllustration() {
  return (
    <svg viewBox="0 0 400 400" fill="none">
      <circle cx="200" cy="200" r="150" fill="rgba(255,255,255,0.06)" stroke="rgba(255,255,255,0.35)" strokeWidth="2" />
      <ellipse cx="200" cy="200" rx="70" ry="150" stroke="rgba(255,255,255,0.25)" strokeWidth="2" />
      <ellipse cx="200" cy="200" rx="150" ry="55" stroke="rgba(255,255,255,0.25)" strokeWidth="2" />
      <path d="M50 200h300M200 50v300" stroke="rgba(255,255,255,0.2)" strokeWidth="2" />
      <path d="M70 290C140 330 300 300 340 150" stroke="#5eead4" strokeWidth="3" strokeDasharray="8 10" strokeLinecap="round" />
      <g transform="translate(330 128) rotate(-35)">
        <path d="M0 0l26 8-26 8 6-8z" fill="#f59e0b" />
      </g>
      <g transform="translate(200 185)">
        <path d="M-70 0 0-32 70 0 0 32z" fill="#fff" />
        <path d="M-42 14v34c24 22 60 22 84 0V14L0 32z" fill="#e2e8f0" />
        <path d="M58 6v46" stroke="#f59e0b" strokeWidth="4" strokeLinecap="round" />
        <circle cx="58" cy="56" r="7" fill="#f59e0b" />
      </g>
      <circle cx="70" cy="290" r="8" fill="#5eead4" />
    </svg>
  );
}
