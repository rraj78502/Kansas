import Link from "next/link";
import Reveal from "./Reveal";

export default function CtaBand() {
  return (
    <section className="section" style={{ paddingTop: 0 }}>
      <div className="container">
        <Reveal className="cta-band">
          <div>
            <h2>Ready to start your journey abroad?</h2>
            <p>Book a free counselling session at our Lokanthali office or online. We&apos;ll help you choose the right country, course and visa.</p>
          </div>
          <div className="cta-actions">
            <Link href="/contact#enquiry" className="btn btn-accent">
              Book Free Counselling
            </Link>
            <Link href="/visa#enquiry" className="btn btn-outline">
              Free Visa Enquiry
            </Link>
          </div>
        </Reveal>
      </div>
    </section>
  );
}
