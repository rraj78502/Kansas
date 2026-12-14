import Link from "next/link";
import Footer from "@/components/Footer";
import Header from "@/components/Header";
import { getContent } from "@/lib/content";

export default async function NotFound() {
  const content = await getContent();
  const { company } = content.settings;
  return (
    <>
      <Header address={company.address} email={company.email} phone={company.phone} whatsapp={content.settings.whatsapp.number} />
      <main id="main">
        <section className="container not-found">
          <h1>Page not found</h1>
          <p className="lead">The page you&apos;re looking for doesn&apos;t exist or has moved.</p>
          <Link href="/" className="btn btn-primary">
            Back to home
          </Link>
        </section>
      </main>
      <Footer content={content} />
    </>
  );
}
