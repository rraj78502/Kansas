import type { Metadata } from "next";
import { pageMeta } from "@/lib/seo";
import Link from "next/link";
import CtaBand from "@/components/CtaBand";
import Icon, { type IconName } from "@/components/Icon";
import PageHero from "@/components/PageHero";
import { getContent } from "@/lib/content";

export const metadata: Metadata = pageMeta({
  title: "Free Study Abroad Tools for Nepali Students",
  description: "Free tools for studying abroad from Nepal: student visa funding calculator, document checklist and guides with official sources.",
  path: "/tools",
});

export default async function ToolsPage() {
  const { features } = await getContent();
  const tools: { href: string; icon: IconName; title: string; text: string; tag: string }[] = [
    { href: "/tools/funding-calculator", icon: "wallet", title: "Funding calculator", text: "How much money you need in the bank for a UK or Australian student visa, in pounds, dollars and rupees.", tag: "No sign-up" },
    { href: "/tools/document-checklist", icon: "check", title: "Document checklist", text: "Every document for your offer, CAS or CoE, visa and travel, ticked off as you go.", tag: "No sign-up" },
    ...(features.practice
      ? [{ href: "/account/practice", icon: "mic", title: "Interview practice", text: "Answer real-style pre-CAS, UKVI, Australia GS and US F-1 questions out loud and get scored feedback.", tag: "Free account" }]
      : []),
    ...(features.chat
      ? [{ href: "/counsellor", icon: "chat", title: "Ask our AI assistant", text: "Quick answers about courses, costs, English tests and visas, any time of day.", tag: "No sign-up" }]
      : []),
    { href: "/guides", icon: "book", title: "Guides", text: "Clear, dated guides with links to the official sources we checked.", tag: "Free" },
  ];
  return (
    <>
      <PageHero path="/tools" title="Free tools for students" crumb="Tools" lead="Plan your money and documents, and practise your interview, before you talk to a counsellor." />
      <section className="section">
        <div className="container">
          <div className="tool-grid">
            {tools.map((t) => (
              <Link key={t.href} href={t.href} className="tool-card">
                <span className="tool-icon">
                  <Icon name={t.icon} size={26} />
                </span>
                <span className="tool-tag">{t.tag}</span>
                <h2>{t.title}</h2>
                <p>{t.text}</p>
                <span className="tool-go">
                  Open <Icon name="arrow" size={16} />
                </span>
              </Link>
            ))}
          </div>
        </div>
      </section>
      <CtaBand />
    </>
  );
}
