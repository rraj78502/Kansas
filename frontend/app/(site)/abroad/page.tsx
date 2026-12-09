import type { Metadata } from "next";
import { pageMeta } from "@/lib/seo";
import Image from "next/image";
import Link from "next/link";
import CtaBand from "@/components/CtaBand";
import RelatedLinks from "@/components/RelatedLinks";
import PageHero from "@/components/PageHero";
import Reveal from "@/components/Reveal";
import { countries, flagUrl } from "@/lib/site";

export const metadata: Metadata = pageMeta({
  title: "Study Abroad Programs from Nepal | UK, USA, Australia, Canada Universities",
  absolute: true,
  description:
    "Compare studying in the UK, USA, Australia, Canada and India: courses, work rights and post-study options. Free advice for Nepali students from Kansas Study Consulting.",
  path: "/abroad",
});

export default function AbroadPage() {
  return (
    <>
      <PageHero
        path="/abroad"
        title="Study Abroad Destinations"
        crumb="Abroad"
        lead="Study and visa services for the UK, USA, Australia, Canada and India, with free advice on choosing the right country."
      />
      <section className="section">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">Following countries</span>
            <h2>Choose your destination</h2>
          </Reveal>
          <div className="grid grid-3">
            {countries.map((c, i) => (
              <Reveal key={c.code} as="article" id={c.code} className="card country-card" delay={(i % 3) * 0.08}>
                <div className="country-flag">
                  <Image src={flagUrl(c.code, 640)} alt={`Flag of ${c.name}`} fill sizes="(max-width: 640px) 100vw, 33vw" />
                </div>
                <div className="country-body">
                  <h3>{c.name}</h3>
                  <p>{c.intro}</p>
                  <ul>
                    {c.points.map((p) => (
                      <li key={p}>{p}</li>
                    ))}
                  </ul>
                  <Link href={`/contact?country=${encodeURIComponent(c.name)}#enquiry`} className="btn btn-ghost">
                    Enquire about {c.short}
                  </Link>
                </div>
              </Reveal>
            ))}
          </div>
          <p className="section-note">
            Planning for the UK or Australia? Work out the money you need with our <Link href="/tools/funding-calculator">funding calculator</Link>, list
            your documents with the <Link href="/tools/document-checklist">document checklist</Link>, or read how we help with your{" "}
            <Link href="/visa">student visa</Link>.
          </p>
        </div>
      </section>
      <RelatedLinks current="/abroad" />
      <CtaBand />
    </>
  );
}
