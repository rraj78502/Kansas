import type { Metadata } from "next";
import CtaBand from "@/components/CtaBand";
import FundingCalculator from "@/components/FundingCalculator";
import PageHero from "@/components/PageHero";
import { getContent } from "@/lib/content";

export const metadata: Metadata = {
  title: "Funding calculator: how much money you need for a student visa",
  description: "Work out the bank balance you need for a UK or Australian student visa, with amounts in rupees.",
  alternates: { canonical: "/tools/funding-calculator" },
};

export default async function Page() {
  const { tools } = await getContent();
  return (
    <>
      <PageHero title="Funding calculator" crumb="Funding calculator" lead="How much money you need to show for a UK or Australian student visa. Free, no sign-up." />
      <section className="section">
        <div className="container" style={{ maxWidth: 1000 }}>
          <FundingCalculator tools={tools} />
        </div>
      </section>
      <CtaBand />
    </>
  );
}
