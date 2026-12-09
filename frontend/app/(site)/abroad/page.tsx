import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import CtaBand from "@/components/CtaBand";
import PageHero from "@/components/PageHero";
import Reveal from "@/components/Reveal";
import { countries, flagUrl } from "@/lib/site";

export const metadata: Metadata = {
  title: "Study Abroad Destinations",
  description:
    "Immigration and visa services for the United Kingdom, USA, Australia, England, India and Canada. Compare destinations and get free advice from Kansas Study Consulting.",
  alternates: { canonical: "/abroad" },
};

export default function AbroadPage() {
  return (
    <>
      <PageHero
        title="Immigration & Visa Services"
        crumb="Abroad"
        lead="We provide study and visa services for the following countries."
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
        </div>
      </section>
      <CtaBand />
    </>
  );
}
