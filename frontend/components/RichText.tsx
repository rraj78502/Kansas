import { Fragment, type ReactNode } from "react";

/**
 * Renders the simple text format used for footer pages, without ever
 * injecting HTML:
 *
 *   ## Heading          ### Smaller heading
 *   - list item         **bold**        https://links.become.clickable
 *
 * Blank lines separate paragraphs.
 */
export default function RichText({ text }: { text: string }) {
  const blocks = text.replace(/\r\n/g, "\n").split(/\n\s*\n/);
  return (
    <div className="rich-text">
      {blocks.map((block, i) => {
        const lines = block.split("\n").filter((l) => l.trim() !== "");
        if (!lines.length) return null;
        const out: ReactNode[] = [];
        let list: string[] = [];
        let para: string[] = [];
        const flushList = () => {
          if (list.length) out.push(<ul key={`u${out.length}`}>{list.map((l, j) => <li key={j}>{inline(l)}</li>)}</ul>);
          list = [];
        };
        const flushPara = () => {
          if (para.length)
            out.push(
              <p key={`p${out.length}`}>
                {para.map((l, j) => (
                  <Fragment key={j}>
                    {j > 0 && <br />}
                    {inline(l)}
                  </Fragment>
                ))}
              </p>,
            );
          para = [];
        };
        for (const raw of lines) {
          const line = raw.trim();
          if (line.startsWith("### ")) {
            flushList(), flushPara();
            out.push(<h3 key={`h${out.length}`}>{inline(line.slice(4))}</h3>);
          } else if (line.startsWith("## ")) {
            flushList(), flushPara();
            out.push(<h2 key={`h${out.length}`}>{inline(line.slice(3))}</h2>);
          } else if (/^[-*] /.test(line)) {
            flushPara();
            list.push(line.slice(2));
          } else {
            flushList();
            para.push(line);
          }
        }
        flushList();
        flushPara();
        return <Fragment key={i}>{out}</Fragment>;
      })}
    </div>
  );
}

const tokenRe = /(\*\*[^*]+\*\*|https?:\/\/[^\s<>"')]+)/g;

function inline(text: string): ReactNode[] {
  return text.split(tokenRe).map((part, i) => {
    if (part.startsWith("**") && part.endsWith("**") && part.length > 4) return <strong key={i}>{part.slice(2, -2)}</strong>;
    if (/^https?:\/\//.test(part)) {
      const trailing = part.match(/[.,;:!?]+$/)?.[0] ?? "";
      const url = trailing ? part.slice(0, -trailing.length) : part;
      return (
        <Fragment key={i}>
          <a href={url} target="_blank" rel="noopener noreferrer nofollow">
            {url.replace(/^https?:\/\//, "")}
          </a>
          {trailing}
        </Fragment>
      );
    }
    return part;
  });
}
