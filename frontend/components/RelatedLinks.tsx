import Link from "next/link";
import Icon, { type IconName } from "@/components/Icon";

const all: { href: string; icon: IconName; title: string; text: string }[] = [
  { href: "/visa-check", icon: "sparkle", title: "Free visa check", text: "Four quick steps; a counsellor replies within 24 hours." },
  { href: "/abroad", icon: "globe", title: "Study abroad destinations", text: "Compare the UK, USA, Australia, Canada and India." },
  { href: "/visa", icon: "shield", title: "Student visa help", text: "Documents, funds and interview preparation, plus common questions." },
  { href: "/tools/funding-calculator", icon: "wallet", title: "Funding calculator", text: "The bank balance you need for a UK or Australian visa, in rupees." },
  { href: "/tools/document-checklist", icon: "check", title: "Document checklist", text: "Every document for your student visa, ticked off as you go." },
  { href: "/pre-departure", icon: "plane", title: "Getting ready to fly", text: "After the visa: your checklist, briefing and first two weeks." },
  { href: "/blog", icon: "book", title: "Study abroad blog", text: "Advice on visas, costs, SOPs and choosing a country." },
  { href: "/about", icon: "users", title: "About us", text: "Who we are and how our four-step process works." },
  { href: "/contact", icon: "pin", title: "Free counselling", text: "Visit us in Lokanthali, Bhaktapur, or send an enquiry." },
];

/** "Explore more" links to the site's other main pages. */
export default function RelatedLinks({ current, title = "Explore more", limit = 4 }: { current: string; title?: string; limit?: number }) {
  const links = all.filter((l) => l.href !== current && !current.startsWith(l.href + "/")).slice(0, limit);
  return (
    <section className="section related-links" aria-labelledby="related-title">
      <div className="container">
        <h2 id="related-title">{title}</h2>
        <div className="grid grid-4">
          {links.map((l) => (
            <Link key={l.href} href={l.href} className="card related-card">
              <span className="icon-box">
                <Icon name={l.icon} />
              </span>
              <strong>{l.title}</strong>
              <span>{l.text}</span>
            </Link>
          ))}
        </div>
      </div>
    </section>
  );
}
