import type { Metadata } from "next";
import Link from "next/link";
import PageHero from "@/components/PageHero";
import VisaCheckForm from "@/components/VisaCheckForm";
import { getContent } from "@/lib/content";
import { pageMeta } from "@/lib/seo";

export const metadata: Metadata = pageMeta({
  title: "Free Visa Eligibility Check for Nepali Students",
  description: "Find out which countries and courses you can apply for. Answer four quick steps and a Kansas counsellor will contact you within 24 hours, free.",
  path: "/visa-check",
});

export default async function VisaCheckPage() {
  const { settings } = await getContent();
  return (
    <>
      <PageHero
        path="/visa-check"
        title="Free Visa Eligibility Check"
        crumb="Free Visa Check"
        lead="Four quick steps, about two minutes. A counsellor will review your answers and contact you within 24 hours."
      />
      <section className="section vc-section">
        <div className="container vc-layout">
          <VisaCheckForm whatsapp={settings.whatsapp.number} />
          <aside className="vc-aside">
            <h2>What happens next</h2>
            <ol>
              <li>A counsellor reviews your education, English score and budget.</li>
              <li>We call or message you within 24 hours with the countries, courses and intakes that suit you.</li>
              <li>If you&apos;d like to go ahead, we help with your application, documents and visa interview.</li>
            </ol>
            <p>
              Prefer to talk now? <Link href="/contact">Contact us</Link> or visit our office in {settings.company.address}.
            </p>
          </aside>
        </div>
      </section>
    </>
  );
}
