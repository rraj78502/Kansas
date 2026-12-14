"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import Icon from "./Icon";
import { telHref } from "@/lib/format";

type Props = { phone: string; whatsapp: string; whatsappLink: string; message: string };

/**
 * Bar fixed to the bottom of the screen on phones: Call · WhatsApp · Free Visa Check.
 * Hidden on larger screens by CSS. Call uses the office phone, or the WhatsApp number when there is none.
 */
export default function MobileActionBar({ phone, whatsapp, whatsappLink, message }: Props) {
  const pathname = usePathname();
  const call = phone ? telHref(phone) : whatsapp ? `tel:+${whatsapp}` : "";
  const wa = whatsapp ? `https://wa.me/${whatsapp}${message ? `?text=${encodeURIComponent(message)}` : ""}` : whatsappLink;
  const onVisaCheck = pathname === "/visa-check";
  return (
    <nav className="mobile-bar" aria-label="Quick contact">
      {call && (
        <a href={call}>
          <Icon name="viber" size={20} />
          Call
        </a>
      )}
      {wa && (
        <a href={wa} target="_blank" rel="noopener noreferrer" className="mobile-bar-wa">
          <Icon name="whatsapp" size={20} />
          WhatsApp
        </a>
      )}
      {onVisaCheck ? (
        <Link href="/contact#enquiry" className="mobile-bar-cta">
          <Icon name="chat" size={20} />
          Book counselling
        </Link>
      ) : (
        <Link href="/visa-check" className="mobile-bar-cta">
          <Icon name="check" size={20} />
          Free Visa Check
        </Link>
      )}
    </nav>
  );
}
