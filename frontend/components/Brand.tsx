import Link from "next/link";

export default function Brand() {
  return (
    <Link href="/" className="brand" aria-label="Kansas Study Consulting home">
      <span className="brand-mark" aria-hidden="true">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src="/logo-mark.png" alt="" width={64} height={44} />
      </span>
      <span className="brand-text">
        <strong>KANSAS</strong>
        <small>Study Consulting Service</small>
      </span>
    </Link>
  );
}
