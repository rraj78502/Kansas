import Link from "next/link";
import Brand from "./Brand";
import Icon from "./Icon";
import NewsletterForm from "./NewsletterForm";
import Social from "./Social";
import { site } from "@/lib/site";

// TODO: pages marked "#" don't exist yet.
const company = [
  { href: "/about", label: "About Us" },
  { href: "/contact", label: "Contact Us" },
  { href: "/#testimonials", label: "Success Gallery" },
  { href: "#", label: "Our Partners" },
  { href: "/visa", label: "Our Services" },
  { href: "#", label: "Terms and Conditions" },
];

const related = [
  { href: "#payments", label: "Payment Option" },
  { href: "#", label: "Placement Partner" },
  { href: "#", label: "Career / Vacancy" },
  { href: "#", label: "Scholarship" },
  { href: "#", label: "Notice" },
  { href: "#", label: "Help & FAQ" },
];

export default function Footer() {
  return (
    <>
      <footer className="site-footer">
        <div className="container footer-grid">
          <div>
            <Brand />
            <p>
              {site.legalName} &mdash; guiding Nepali students to study abroad with honest advice and end-to-end visa
              support.
            </p>
            <p className="footer-contact">
              <span>
                <Icon name="pin" size={16} /> {site.address}
              </span>
              <a href={`mailto:${site.email}`}>
                <Icon name="mail" size={16} /> {site.email}
              </a>
            </p>
            <Social />
          </div>
          <div>
            <h4>Company</h4>
            <ul>
              {company.map((l) => (
                <li key={l.label}>
                  <Link href={l.href}>{l.label}</Link>
                </li>
              ))}
            </ul>
          </div>
          <div>
            <h4>Related Links</h4>
            <ul>
              {related.map((l) => (
                <li key={l.label}>
                  <Link href={l.href}>{l.label}</Link>
                </li>
              ))}
            </ul>
          </div>
          <div>
            <h4>Newsletter</h4>
            <p>Get scholarship alerts, intake dates and visa updates in your inbox.</p>
            <NewsletterForm />
            <h4 id="payments" className="payments-title">
              We Accept
            </h4>
            <div className="payments">
              {site.payments.map((p) => (
                <span key={p} className={`pay-badge ${p.toLowerCase()}`}>
                  {p}
                </span>
              ))}
            </div>
            <Link className="instructor-link" href="/contact?subject=Becoming%20an%20instructor#enquiry">
              Become an Instructor &rarr;
            </Link>
          </div>
        </div>
        <div className="container footer-bottom">
          <span>
            &copy; {site.copyrightYear} {site.legalName}. All rights reserved.
          </span>
          <span>{site.domain}</span>
        </div>
      </footer>
      <a className="chat-fab" href={site.social.whatsapp} aria-label="Chat with us on WhatsApp" target="_blank" rel="noopener noreferrer">
        <Icon name="whatsapp" />
      </a>
    </>
  );
}
