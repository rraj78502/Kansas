import type { Metadata } from "next";
import { notFound } from "next/navigation";
import LeadFormView from "@/components/forms/LeadFormView";
import { fetchPublicForm } from "@/lib/forms";
import { pageMeta } from "@/lib/seo";

type Params = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Params): Promise<Metadata> {
  const { slug } = await params;
  const form = await fetchPublicForm(slug);
  if (!form) return { title: "Form not found", robots: { index: false } };
  // Campaign forms shouldn't compete with the main pages in search results.
  return pageMeta({ title: form.title, description: form.intro || form.title, path: `/f/${form.slug}`, noindex: true });
}

export default async function LeadFormPage({ params }: Params) {
  const { slug } = await params;
  const form = await fetchPublicForm(slug);
  if (!form) notFound();
  return (
    <section className="section lf-section">
      <div className="container">
        <div className="lf-card">
          <span className="eyebrow">Kansas Study Consulting</span>
          <h1>{form.title}</h1>
          {form.intro && <p className="lf-intro">{form.intro}</p>}
          <LeadFormView form={form} />
          <p className="lf-privacy">Your details are only used by Kansas counsellors to contact you about studying abroad.</p>
        </div>
      </div>
    </section>
  );
}
