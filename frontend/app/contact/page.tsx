import type { Metadata } from "next";
import { Suspense } from "react";
import EnquiryForm from "@/components/EnquiryForm";
import Icon from "@/components/Icon";
import PageHero from "@/components/PageHero";
import Reveal from "@/components/Reveal";
import Social from "@/components/Social";
import { site } from "@/lib/site";

export const metadata: Metadata = {
  title: "Contact Us",
  description:
    "Get in touch with Kansas Study Consulting in Lokanthali, Bhaktapur. Book free study-abroad counselling or ask about your visa.",
  alternates: { canonical: "/contact" },
};

export default function ContactPage() {
  return (
    <>
      <PageHero title="Contact Us" crumb="Contact Us" lead="Visit our office, send us a message or reach us on social media." />
      <section className="section" id="enquiry">
        <div className="container contact-grid">
          <Reveal>
            <span className="eyebrow">Contact</span>
            <h2>GET IN TOUCH!</h2>
            <p className="lead">Have a question about studying abroad? Fill in the form and our team will contact you.</p>
            <div className="info-list">
              <div className="info-item">
                <div className="icon-box">
                  <Icon name="pin" />
                </div>
                <div>
                  <strong>Office Address</strong>
                  <span>{site.address}</span>
                </div>
              </div>
              <div className="info-item">
                <div className="icon-box">
                  <Icon name="mail" />
                </div>
                <div>
                  <strong>Email</strong>
                  <a href={`mailto:${site.email}`}>{site.email}</a>
                </div>
              </div>
            </div>
            <h3>Follow us</h3>
            <Social only={["facebook", "whatsapp", "linkedin", "instagram"]} />
          </Reveal>
          <Reveal className="form-card" delay={0.1}>
            <Suspense>
              <EnquiryForm source="contact" />
            </Suspense>
          </Reveal>
        </div>
        <div className="container">
          <iframe
            className="map-frame"
            src={site.mapEmbed}
            title="Map showing Lokanthali, Bhaktapur"
            loading="lazy"
            referrerPolicy="no-referrer-when-downgrade"
          />
        </div>
      </section>
    </>
  );
}
