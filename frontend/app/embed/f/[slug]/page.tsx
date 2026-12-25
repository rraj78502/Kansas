import type { Metadata } from "next";
import { notFound } from "next/navigation";
import EmbedResizer from "@/components/forms/EmbedResizer";
import LeadFormView from "@/components/forms/LeadFormView";
import { fetchPublicForm } from "@/lib/forms";

type Params = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Params): Promise<Metadata> {
  const { slug } = await params;
  const form = await fetchPublicForm(slug);
  return { title: form?.title ?? "Form not found", robots: { index: false, follow: false } };
}

export default async function EmbeddedLeadForm({ params }: Params) {
  const { slug } = await params;
  const form = await fetchPublicForm(slug);
  if (!form) notFound();
  return (
    <div className="lf-embed-wrap">
      <h1 className="lf-embed-title">{form.title}</h1>
      {form.intro && <p className="lf-intro">{form.intro}</p>}
      <LeadFormView form={form} mode="embed" />
      <p className="lf-privacy">
        Form by{" "}
        <a href="https://kansas.edu.np" target="_blank" rel="noopener noreferrer">
          Kansas Study Consulting
        </a>
        . Your details are only used to contact you about studying abroad.
      </p>
      <EmbedResizer slug={form.slug} />
    </div>
  );
}
