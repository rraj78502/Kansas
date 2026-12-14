import Footer from "@/components/Footer";
import Header from "@/components/Header";
import LeadPopup from "@/components/LeadPopup";
import CookieConsent from "@/components/CookieConsent";
import VisitTracker from "@/components/VisitTracker";
import WhatsAppButton from "@/components/WhatsAppButton";
import MobileActionBar from "@/components/MobileActionBar";
import { getContent } from "@/lib/content";
import Icon from "@/components/Icon";
import JsonLd from "@/components/JsonLd";
import { siteGraph } from "@/lib/seo";

export default async function SiteLayout({ children }: { children: React.ReactNode }) {
  const content = await getContent();
  const { company } = content.settings;

  return (
    <>
      <JsonLd data={siteGraph(content.settings)} />
      <Header address={company.address} email={company.email} phone={company.phone} whatsapp={content.settings.whatsapp.number} />
      <main id="main">{children}</main>
      <Footer content={content} />
      {content.settings.whatsapp.number ? (
        <WhatsAppButton number={content.settings.whatsapp.number} message={content.settings.whatsapp.message} />
      ) : (
        content.settings.social.whatsapp && <WhatsAppLink href={content.settings.social.whatsapp} />
      )}
      <MobileActionBar phone={company.phone} whatsapp={content.settings.whatsapp.number} whatsappLink={content.settings.social.whatsapp} message={content.settings.whatsapp.message} />
      <LeadPopup />
      <CookieConsent />
      <VisitTracker />
    </>
  );
}

/** Fallback when only a WhatsApp link (not a number) is set in the admin panel. */
function WhatsAppLink({ href }: { href: string }) {
  return (
    <a className="chat-fab" href={href} aria-label="Chat with us on WhatsApp" target="_blank" rel="noopener noreferrer">
      <Icon name="whatsapp" size={28} />
    </a>
  );
}
