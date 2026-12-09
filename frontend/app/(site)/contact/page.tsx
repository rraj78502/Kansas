import type { Metadata } from "next";
import { pageMeta } from "@/lib/seo";
import { Suspense } from "react";
import EnquiryForm from "@/components/EnquiryForm";
import Icon from "@/components/Icon";
import RelatedLinks from "@/components/RelatedLinks";
import PageHero from "@/components/PageHero";
import Reveal from "@/components/Reveal";
import Social from "@/components/Social";
import { getContent } from "@/lib/content";
import { mapEmbedUrl, telHref } from "@/lib/format";

export const metadata: Metadata = pageMeta({
  title: "Contact Kansas Study Consulting | Free Counselling, Lokanthali Bhaktapur",
  absolute: true,
  description:
    "Visit Kansas Study Consulting in Lokanthali, Bhaktapur, or send an enquiry online. Book free study abroad counselling or ask about your student visa.",
  path: "/contact",
});

export default async function ContactPage() {
  const { company, social } = (await getContent()).settings;
  return (
    <>
      <PageHero path="/contact" title="Contact Us" crumb="Contact Us" lead="Visit our office, send us a message or reach us on social media." />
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
                  <span>{company.address}</span>
                </div>
              </div>
              {company.phone && (
                <div className="info-item">
                  <div className="icon-box">
                    <Icon name="viber" />
                  </div>
                  <div>
                    <strong>Phone</strong>
                    <a href={telHref(company.phone)}>{company.phone}</a>
                  </div>
                </div>
              )}
              <div className="info-item">
                <div className="icon-box">
                  <Icon name="mail" />
                </div>
                <div>
                  <strong>Email</strong>
                  <a href={`mailto:${company.email}`}>{company.email}</a>
                </div>
              </div>
              {company.officeHours && (
                <div className="info-item">
                  <div className="icon-box">
                    <Icon name="globe" />
                  </div>
                  <div>
                    <strong>Office hours</strong>
                    <span>{company.officeHours}</span>
                  </div>
                </div>
              )}
            </div>
            {Object.values(social).some(Boolean) && (
              <>
                <h3>Follow us</h3>
                <Social links={social} />
              </>
            )}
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
            src={mapEmbedUrl(company.mapQuery || company.address)}
            title={`Map showing ${company.address}`}
            loading="lazy"
            referrerPolicy="no-referrer-when-downgrade"
          />
        </div>
      </section>
      <RelatedLinks current="/contact" />
    </>
  );
}
