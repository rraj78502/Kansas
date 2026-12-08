import Link from "next/link";

export default function PageHero({ title, crumb, lead }: { title: string; crumb: string; lead?: string }) {
  return (
    <section className="page-hero">
      <div className="container">
        <ol className="breadcrumb">
          <li>
            <Link href="/">Home</Link>
          </li>
          <li aria-current="page">{crumb}</li>
        </ol>
        <h1>{title}</h1>
        {lead && <p>{lead}</p>}
      </div>
    </section>
  );
}
