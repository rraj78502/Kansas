import type { Metadata } from "next";
import Link from "next/link";
import Icon from "@/components/Icon";
import { IeltsFooter } from "@/components/ielts/IeltsShell";
import LastPractice from "@/components/ielts/LastPractice";
import TryListening from "@/components/ielts/TryListening";
import { getHome } from "@/lib/ielts-server";

export const metadata: Metadata = {
  title: { absolute: "Free IELTS Practice Tests with AI Feedback | Kansas Study Consulting" },
  alternates: { canonical: "/ielts" },
};
export const dynamic = "force-dynamic";

const features = [
  { icon: "headphones", title: "Listening", text: "Four-part tests with the audioscript, speed control and a guide that shows where each answer is heard." },
  { icon: "book", title: "Reading", text: "Three passages side by side with the questions. Highlight, make notes and look up any word with one click." },
  { icon: "pen", title: "Writing", text: "Task 1 charts and Task 2 essays with a word counter, model answers and AI marking on all four criteria." },
  { icon: "mic", title: "Speaking", text: "Hear the examiner, answer out loud and get feedback on fluency, vocabulary and grammar from your transcript." },
] as const;

export default async function IeltsHome() {
  const home = await getHome();
  return (
    <>
      <div className="ielts-page ih">
        <section className="ih-hero">
          <div>
            <p className="ih-kicker">Free for every student</p>
            <h1>Practise IELTS the way the test feels</h1>
            <p className="ih-lead">
              Full Academic and General Training practice tests written by the Kansas team, with instant marking, band scores and AI feedback on your writing and
              speaking.
            </p>
            <div className="ih-ctas">
              <Link className="ielts-btn" href="/ielts/practice">
                Academic tests <Icon name="arrow" size={16} />
              </Link>
              <Link className="ielts-btn ielts-btn-light" href="/ielts/practice/general-training">
                General Training tests
              </Link>
            </div>
          </div>
          {home?.listening && (
            <div className="ih-card">
              <h2>
                <Icon name="headphones" size={18} /> Try a listening question
              </h2>
              <TryListening data={home.listening} />
            </div>
          )}
        </section>

        <LastPractice />

        <section className="ih-features" aria-label="What you can practise">
          {features.map((f) => (
            <div key={f.title}>
              <Icon name={f.icon} size={22} />
              <h3>{f.title}</h3>
              <p>{f.text}</p>
            </div>
          ))}
        </section>

        {home && (home.vocab.length > 0 || home.passages.length > 0) && (
          <section className="ih-grid">
            {home.vocab.length > 0 && (
              <div className="ih-card">
                <h2>
                  <Icon name="star" size={18} /> Words from our passages
                </h2>
                {home.vocab.map((v) => (
                  <div key={v.word} className="ih-word">
                    <strong>{v.word}</strong>
                    <p>{v.definition}</p>
                    <blockquote>“{v.context}”</blockquote>
                    <Link href={v.source} className="muted">
                      {v.sourceName}
                    </Link>
                  </div>
                ))}
                <Link href="/ielts/vocabulary" className="ih-more">
                  All vocabulary <Icon name="arrow" size={14} />
                </Link>
              </div>
            )}
            {home.passages.length > 0 && (
              <div className="ih-card">
                <h2>
                  <Icon name="book" size={18} /> Start reading
                </h2>
                {home.passages.map((p) => (
                  <Link key={p.source} href={p.source} className="ih-passage">
                    <strong>{p.title}</strong>
                    <p>{p.excerpt}</p>
                    <small className="muted">{p.name}</small>
                  </Link>
                ))}
              </div>
            )}
          </section>
        )}

        <section className="ih-help">
          <div>
            <h2>Want a teacher to check your progress?</h2>
            <p>Kansas counsellors help you choose between IELTS, PTE and TOEFL, plan your test date and meet university requirements.</p>
          </div>
          <Link className="ielts-btn" href="/contact">
            Talk to a counsellor
          </Link>
        </section>
      </div>
      <IeltsFooter />
    </>
  );
}
