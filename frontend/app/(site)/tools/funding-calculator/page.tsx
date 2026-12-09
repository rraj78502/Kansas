import type { Metadata } from "next";
import RelatedLinks from "@/components/RelatedLinks";
import { pageMeta } from "@/lib/seo";
import CtaBand from "@/components/CtaBand";
import FundingCalculator from "@/components/FundingCalculator";
import PageHero from "@/components/PageHero";
import { getContent } from "@/lib/content";

export const metadata: Metadata = pageMeta({
  title: "Student Visa Funding Calculator (UK & Australia) in NPR",
  description: "Work out the bank balance you need for a UK or Australian student visa, with amounts in pounds, Australian dollars and Nepali rupees.",
  path: "/tools/funding-calculator",
});

export default async function Page() {
  const { tools } = await getContent();
  return (
    <>
      <PageHero path="/tools/funding-calculator" parent={{ name: "Tools", href: "/tools" }} title="Student visa funding calculator" crumb="Funding calculator" lead="How much money you need to show for a UK or Australian student visa. Free, no sign-up." />
      <section className="section">
        <div className="container" style={{ maxWidth: 1000 }}>
          <FundingCalculator tools={tools} />
        </div>
      </section>
      <CtaBand />
      <RelatedLinks current="/tools/funding-calculator" />
    </>
  );
}
