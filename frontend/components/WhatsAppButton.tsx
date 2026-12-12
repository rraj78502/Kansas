"use client";

import { useEffect, useState } from "react";

type Props = { number: string; message: string };

const SEEN_KEY = "kansas-wa-seen";

/** WhatsApp logo: speech bubble with a phone handset. */
function WhatsAppGlyph() {
  return (
    <svg viewBox="0 0 32 32" width="30" height="30" aria-hidden="true">
      <path
        fill="currentColor"
        d="M16 3C8.8 3 3 8.7 3 15.8c0 2.5.7 4.9 2 7L3 29l6.4-2a13 13 0 0 0 6.6 1.8c7.2 0 13-5.7 13-12.9C29 8.7 23.2 3 16 3Zm0 23.6c-2.2 0-4.3-.6-6.1-1.7l-.4-.3-3.8 1.2 1.2-3.7-.3-.4a10.6 10.6 0 0 1-1.8-5.9C4.8 9.9 9.8 5.1 16 5.1s11.2 4.8 11.2 10.7S22.2 26.6 16 26.6Z"
      />
      <path
        fill="currentColor"
        d="M22.2 18.6c-.3-.2-2-1-2.3-1.1-.3-.1-.5-.2-.8.2l-1 1.3c-.2.2-.4.3-.7.1a8.8 8.8 0 0 1-4.4-3.8c-.3-.6.3-.5.9-1.7.1-.2 0-.4 0-.6l-1-2.5c-.3-.7-.6-.6-.8-.6h-.7c-.2 0-.6.1-.9.4-.3.3-1.2 1.1-1.2 2.8s1.2 3.3 1.4 3.5c.2.2 2.4 3.7 5.9 5.2 2.2.9 3 1 4.1.8.7-.1 2-.8 2.3-1.6.3-.8.3-1.5.2-1.6-.1-.2-.3-.3-.6-.4Z"
      />
    </svg>
  );
}

/** Floating WhatsApp chat button. Opens the app on phones and WhatsApp Web on computers. */
export default function WhatsAppButton({ number, message }: Props) {
  const [bounce, setBounce] = useState(false);
  const text = encodeURIComponent(message);
  const appLink = `https://wa.me/${number}${message ? `?text=${text}` : ""}`;

  useEffect(() => {
    try {
      if (!localStorage.getItem(SEEN_KEY)) {
        setBounce(true);
        localStorage.setItem(SEEN_KEY, String(Date.now()));
      }
    } catch {
      // storage blocked: skip the animation
    }
  }, []);

  function open(e: React.MouseEvent<HTMLAnchorElement>) {
    const mobile = /Android|iPhone|iPad|iPod|Mobile/i.test(navigator.userAgent);
    if (mobile) return; // wa.me opens the WhatsApp app
    e.preventDefault();
    window.open(`https://web.whatsapp.com/send?phone=${number}${message ? `&text=${text}` : ""}`, "_blank", "noopener,noreferrer");
  }

  return (
    <a
      className={`chat-fab${bounce ? " bounce" : ""}`}
      href={appLink}
      onClick={open}
      target="_blank"
      rel="noopener noreferrer"
      aria-label="Chat with us on WhatsApp"
      title="Chat with us on WhatsApp"
      onAnimationEnd={() => setBounce(false)}
    >
      <WhatsAppGlyph />
      <span className="chat-fab-label">Chat with us</span>
    </a>
  );
}
