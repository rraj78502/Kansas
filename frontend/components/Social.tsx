import Icon from "./Icon";
import type { SocialKey } from "@/lib/site";

const labels: Record<SocialKey, string> = {
  facebook: "Facebook",
  messenger: "Facebook Messenger",
  whatsapp: "WhatsApp",
  viber: "Viber",
  linkedin: "LinkedIn",
  instagram: "Instagram",
  tiktok: "TikTok",
  youtube: "YouTube",
};

const order: SocialKey[] = ["facebook", "instagram", "tiktok", "youtube", "messenger", "whatsapp", "viber", "linkedin"];

/** Icons for the social links that have been filled in (admin panel → Company settings). */
export default function Social({ links, only }: { links: Record<SocialKey, string>; only?: SocialKey[] }) {
  const keys = (only ?? order).filter((k) => links[k]);
  if (!keys.length) return null;
  return (
    <div className="social">
      {keys.map((k) => (
        <a key={k} href={links[k]} aria-label={labels[k]} target="_blank" rel="noopener noreferrer">
          <Icon name={k} />
        </a>
      ))}
    </div>
  );
}
