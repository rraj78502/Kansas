import Icon from "./Icon";
import { site, type SocialKey } from "@/lib/site";

const labels: Record<SocialKey, string> = {
  facebook: "Facebook",
  messenger: "Facebook Messenger",
  whatsapp: "WhatsApp",
  viber: "Viber",
  linkedin: "LinkedIn",
  instagram: "Instagram",
};

export default function Social({ only }: { only?: SocialKey[] }) {
  const keys = only ?? (Object.keys(site.social) as SocialKey[]);
  return (
    <div className="social">
      {keys.map((k) => (
        <a key={k} href={site.social[k]} aria-label={labels[k]} target="_blank" rel="noopener noreferrer">
          <Icon name={k} />
        </a>
      ))}
    </div>
  );
}
