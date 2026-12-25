// Pages meant to be shown inside other websites (iframe). No header, footer,
// chat button or cookie banner; next.config.ts allows framing only here.
export default function EmbedLayout({ children }: { children: React.ReactNode }) {
  return <main className="embed-main">{children}</main>;
}
