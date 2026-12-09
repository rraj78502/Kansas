import type { Metadata } from "next";
import { pageMeta } from "@/lib/seo";
import Link from "next/link";
import ChatBox from "@/components/ChatBox";
import PageHero from "@/components/PageHero";
import { getContent } from "@/lib/content";

export const metadata: Metadata = pageMeta({
  title: "Ask Our AI Study Abroad Assistant",
  description: "Free answers about studying in the UK, USA, Australia, Canada and India: courses, costs, English tests and visas.",
  path: "/counsellor",
});

export default async function CounsellorPage() {
  const { settings, features } = await getContent();
  return (
    <>
      <PageHero path="/counsellor" title="Ask our AI assistant" crumb="AI assistant" lead="Free, instant answers about studying abroad. For advice about your own case, book a free session with a counsellor." />
      <section className="section">
        <div className="container" style={{ maxWidth: 820 }}>
          {features.chat ? (
            <ChatBox companyName={settings.company.shortName} />
          ) : (
            <div className="chat-offline">
              <h2>The AI assistant is offline right now</h2>
              <p>
                Our counsellors are happy to help. <Link href="/contact#enquiry">Send us an enquiry</Link> and we&apos;ll get back to you.
              </p>
            </div>
          )}
        </div>
      </section>
    </>
  );
}
