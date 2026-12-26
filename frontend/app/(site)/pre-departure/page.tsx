import type { Metadata } from "next";
import Link from "next/link";
import CtaBand from "@/components/CtaBand";
import Icon, { type IconName } from "@/components/Icon";
import JsonLd from "@/components/JsonLd";
import PageHero from "@/components/PageHero";
import RelatedLinks from "@/components/RelatedLinks";
import Reveal from "@/components/Reveal";
import { faqGraph, pageMeta } from "@/lib/seo";

export const metadata: Metadata = pageMeta({
  title: "Pre-Departure Support for Nepali Students | Getting Ready to Fly",
  absolute: true,
  description:
    "Visa granted? Kansas helps you get ready to fly: a personal checklist counted back from your flight date, a group briefing, and what to expect when you land.",
  path: "/pre-departure",
});

// Our own wording. General steps only: country rules come from the student's counsellor and our checked country guides.
const areas: { icon: IconName; title: string; text: string }[] = [
  { icon: "file", title: "Documents", text: "Check your visa details against your passport, and keep originals in your hand luggage with copies saved online." },
  { icon: "plane", title: "Travel", text: "Book a flight that fits your visa start date and course start, check baggage rules, and plan how you get from the airport." },
  { icon: "wallet", title: "Money", text: "Settle the fees you need to, arrange money for your first month, and make sure you can pay and receive money abroad." },
  { icon: "shield", title: "Health and insurance", text: "Know your health cover, pack the medicines you take with prescriptions, and keep copies of your medical records." },
  { icon: "briefcase", title: "Packing", text: "Pack for the season you land in, keep chargers and an adaptor to hand, and check what you may not bring in." },
  { icon: "pin", title: "Your first two weeks", text: "Tell your family you arrived, check in, get a local SIM, enrol and go to orientation, and register with a doctor if needed." },
];

const steps = [
  { title: "Your visa is granted", text: "Your counsellor moves your application on, and your “Getting ready to fly” page opens in your student account." },
  { title: "Add your flight", text: "Enter your flight date and every task gets a due date, counted back from the day you leave Nepal." },
  { title: "Come to a briefing", text: "We run group briefings before each intake: the airport, your first week, and time for your questions and your family's." },
  { title: "Tick it off and fly", text: "Your counsellor sees your progress and follows up on anything still open. Print a one-page sheet for travel day." },
];

const faqs = [
  {
    q: "When does the pre-departure checklist open?",
    a: "As soon as your counsellor records your visa as granted. Sign in to your student account with the same email you gave us and it appears on your overview.",
  },
  {
    q: "When should I book my flight?",
    a: "Once your visa is granted and you know your course start date. Make sure you land after your visa starts and in time for enrolment. Your counsellor can check the dates with you before you pay.",
  },
  {
    q: "What should I keep in my hand luggage?",
    a: "Your passport, visa or grant letter, offer and enrolment letters, accommodation details, insurance details, proof of funds and any medicines you need on the way. Never put these in checked baggage.",
  },
  {
    q: "Can my parents come to the briefing?",
    a: "Yes. Families often have as many questions as students, and they are welcome to join.",
  },
  {
    q: "Where do your country tips come from?",
    a: "Our team writes them from official government and university sources and shows the date each part was last checked. Rules change, so always check the source and ask us if anything is unclear.",
  },
];

export default function PreDeparturePage() {
  return (
    <>
      <PageHero
        path="/pre-departure"
        title="Getting Ready to Fly"
        crumb="Pre-departure"
        lead="Your visa is only the start. We help you sort out everything between the visa and your first week abroad."
      />

      <section className="section">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">After the visa</span>
            <h2>Six things to sort out before and after you fly</h2>
            <p>Your personal checklist covers each of these, with dates that count back from your flight.</p>
          </Reveal>
          <div className="grid grid-3">
            {areas.map((a, i) => (
              <Reveal key={a.title} as="article" className="card" delay={i * 0.06}>
                <div className="icon-box">
                  <Icon name={a.icon} />
                </div>
                <h3>{a.title}</h3>
                <p>{a.text}</p>
              </Reveal>
            ))}
          </div>
        </div>
      </section>

      <section className="section section-soft">
        <div className="container">
          <Reveal className="section-head">
            <span className="eyebrow">How it works</span>
            <h2>From visa to arrival, step by step</h2>
          </Reveal>
          <ol className="pd-steps">
            {steps.map((s, i) => (
              <Reveal key={s.title} as="li" className="card" delay={i * 0.08}>
                <span className="pd-num">{String(i + 1).padStart(2, "0")}</span>
                <h3>{s.title}</h3>
                <p>{s.text}</p>
              </Reveal>
            ))}
          </ol>
          <p className="pd-cta">
            <Link href="/account" className="btn btn-primary">
              Open my student account
            </Link>
            <Link href="/tools/document-checklist" className="btn btn-ghost">
              Visa document checklist
            </Link>
          </p>
        </div>
      </section>

      <section className="section" id="faq">
        <div className="container faq-wrap">
          <Reveal className="section-head">
            <span className="eyebrow">Questions</span>
            <h2>Before you fly: common questions</h2>
          </Reveal>
          <div className="faq-list">
            {faqs.map((f) => (
              <details key={f.q} className="faq-item">
                <summary>
                  <h3>{f.q}</h3>
                </summary>
                <p>{f.a}</p>
              </details>
            ))}
          </div>
        </div>
        <JsonLd data={faqGraph(faqs)} />
      </section>

      <CtaBand />
      <RelatedLinks current="/pre-departure" />
    </>
  );
}
