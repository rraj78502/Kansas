import Link from "next/link";
import JsonLd from "@/components/JsonLd";
import { breadcrumbGraph } from "@/lib/seo";

type Props = {
  title: string;
  crumb: string;
  lead?: string;
  /** This page's path; adds BreadcrumbList structured data. */
  path?: string;
  /** A level between Home and this page, e.g. Tools. */
  parent?: { name: string; href: string };
};

export default function PageHero({ title, crumb, lead, path, parent }: Props) {
  return (
    <section className="page-hero">
      <div className="container">
        <nav aria-label="Breadcrumb">
          <ol className="breadcrumb">
            <li>
              <Link href="/">Home</Link>
            </li>
            {parent && (
              <li>
                <Link href={parent.href}>{parent.name}</Link>
              </li>
            )}
            <li aria-current="page">{crumb}</li>
          </ol>
        </nav>
        <h1>{title}</h1>
        {lead && <p>{lead}</p>}
      </div>
      {path && (
        <JsonLd
          data={breadcrumbGraph([{ name: "Home", path: "/" }, ...(parent ? [{ name: parent.name, path: parent.href }] : []), { name: crumb, path }])}
        />
      )}
    </section>
  );
}
