"use client";

import { forwardRef, useCallback, useEffect, useImperativeHandle, useRef, useState } from "react";
import Icon from "@/components/Icon";
import { formatClock, guideRanges, type GuideRef, type ScriptLine } from "@/lib/ielts";
import { MarkedText } from "./Passage";

export type PlayerHandle = { seekLine: (i: number) => void };

const speeds = [0.75, 1, 1.25, 1.5, 2];

/** Plays the recording, or, when a part has no recording yet, reads the
 *  script aloud with the browser's voices. Reports the line being spoken. */
const AudioPlayer = forwardRef<PlayerHandle, { src?: string; script: ScriptLine[]; onLine: (i: number) => void; hint?: string }>(function AudioPlayer(
  { src, script, onLine, hint },
  ref,
) {
  return src ? <FilePlayer ref={ref} src={src} script={script} onLine={onLine} hint={hint} /> : <VoicePlayer ref={ref} script={script} onLine={onLine} hint={hint} />;
});
export default AudioPlayer;

function Hint({ hint }: { hint?: string }) {
  const [open, setOpen] = useState(false);
  if (!hint) return null;
  return (
    <span className="ia-hint">
      <button className="ielts-icon-btn" onClick={() => setOpen(!open)} aria-expanded={open} aria-label="Hint">
        <Icon name="help" size={17} />
      </button>
      {open && (
        <span className="ia-hint-pop" role="note">
          {hint}
        </span>
      )}
    </span>
  );
}

const FilePlayer = forwardRef<PlayerHandle, { src: string; script: ScriptLine[]; onLine: (i: number) => void; hint?: string }>(function FilePlayer(
  { src, script, onLine, hint },
  ref,
) {
  const audio = useRef<HTMLAudioElement>(null);
  const [playing, setPlaying] = useState(false);
  const [time, setTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [rate, setRate] = useState(1);
  const [volume, setVolume] = useState(1);
  const [muted, setMuted] = useState(false);
  const [error, setError] = useState("");
  const timed = script.some((l) => l.start != null);

  useImperativeHandle(ref, () => ({
    seekLine: (i) => {
      const t = script[i]?.start;
      if (t != null && audio.current) audio.current.currentTime = t;
    },
  }));

  useEffect(() => {
    if (!timed) return;
    let line = -1;
    script.forEach((l, i) => {
      if (l.start != null && l.start <= time) line = i;
    });
    onLine(line);
  }, [time, timed, script, onLine]);

  const skip = (d: number) => {
    if (audio.current) audio.current.currentTime = Math.max(0, Math.min(duration, audio.current.currentTime + d));
  };
  const toggle = () => {
    const a = audio.current;
    if (!a) return;
    if (a.paused) a.play().catch(() => setError("Couldn't play the recording."));
    else a.pause();
  };
  return (
    <div className="ia-player">
      <audio
        ref={audio}
        src={src}
        preload="metadata"
        onPlay={() => setPlaying(true)}
        onPause={() => setPlaying(false)}
        onTimeUpdate={(e) => setTime(e.currentTarget.currentTime)}
        onLoadedMetadata={(e) => setDuration(e.currentTarget.duration)}
        onError={() => setError("The recording couldn't be loaded.")}
      />
      <button className="ia-play" onClick={toggle} aria-label={playing ? "Pause" : "Play"}>
        <Icon name={playing ? "pause" : "play"} size={20} />
      </button>
      <input
        className="ia-scrub"
        type="range"
        min={0}
        max={duration || 0}
        step={0.1}
        value={time}
        onChange={(e) => {
          if (audio.current) audio.current.currentTime = Number(e.target.value);
        }}
        aria-label="Position"
      />
      <span className="ia-time">
        {formatClock(time)} / {formatClock(duration)}
      </span>
      <div className="ia-tools">
        <button className="ielts-icon-btn" onClick={() => skip(-10)} aria-label="Back 10 seconds" title="Back 10 seconds">
          <Icon name="back10" size={17} />
          <small>10</small>
        </button>
        <button className="ielts-icon-btn" onClick={() => skip(10)} aria-label="Forward 10 seconds" title="Forward 10 seconds">
          <Icon name="fwd10" size={17} />
          <small>10</small>
        </button>
        <select
          className="ia-speed"
          value={rate}
          onChange={(e) => {
            const r = Number(e.target.value);
            setRate(r);
            if (audio.current) audio.current.playbackRate = r;
          }}
          aria-label="Playback speed"
        >
          {speeds.map((s) => (
            <option key={s} value={s}>
              {s}x
            </option>
          ))}
        </select>
        <button
          className="ielts-icon-btn"
          onClick={() => {
            setMuted(!muted);
            if (audio.current) audio.current.muted = !muted;
          }}
          aria-label={muted ? "Unmute" : "Mute"}
          aria-pressed={muted}
        >
          <Icon name={muted ? "x" : "volume"} size={17} />
        </button>
        <input
          className="ia-volume"
          type="range"
          min={0}
          max={1}
          step={0.05}
          value={muted ? 0 : volume}
          onChange={(e) => {
            const v = Number(e.target.value);
            setVolume(v);
            setMuted(v === 0);
            if (audio.current) {
              audio.current.volume = v;
              audio.current.muted = v === 0;
            }
          }}
          aria-label="Volume"
        />
        <Hint hint={hint} />
      </div>
      {error && <p className="ielts-error">{error}</p>}
    </div>
  );
});

// ---- Computer voice ----

const femaleNames = /female|woman|libby|sonia|hazel|susan|serena|kate|moira|karen|samantha|victoria|fiona|tessa|zira|aria|jenny|emma|amy|olivia|natasha|veena|heera/i;
const maleNames = /\bmale\b|\bman\b|daniel|george|ryan|thomas|oliver|arthur|david|mark|guy|alex|fred|rishi|ravi|james|brian/i;
const femaleSpeaker = /woman|female|girl|mrs|ms|miss|lady|mother|sister|receptionist|she\b|sarah|anna|emma|lucy|maria|jane|kate|sophie|linda|helen|julia|tutor 2|^w$/i;

function pickVoices(speakers: string[]) {
  const all = typeof window !== "undefined" && "speechSynthesis" in window ? window.speechSynthesis.getVoices() : [];
  const en = all.filter((v) => v.lang.startsWith("en"));
  const gb = en.filter((v) => /GB|AU|IE|NZ/.test(v.lang));
  const pool = gb.length >= 2 ? gb : en;
  const female = pool.filter((v) => femaleNames.test(v.name) && !/\bmale\b/i.test(v.name.replace(/female/i, "")));
  const male = pool.filter((v) => maleNames.test(v.name) && !femaleNames.test(v.name));
  const map = new Map<string, SpeechSynthesisVoice | null>();
  let f = 0;
  let m = 0;
  let any = 0;
  for (const s of speakers) {
    if (map.has(s)) continue;
    const isF = femaleSpeaker.test(s);
    const list = isF ? female : male;
    if (list.length) map.set(s, list[(isF ? f++ : m++) % list.length]);
    else map.set(s, pool[any++ % Math.max(1, pool.length)] ?? null);
  }
  return map;
}

const VoicePlayer = forwardRef<PlayerHandle, { script: ScriptLine[]; onLine: (i: number) => void; hint?: string }>(function VoicePlayer({ script, onLine, hint }, ref) {
  const [supported, setSupported] = useState(true);
  const [playing, setPlaying] = useState(false);
  const [index, setIndex] = useState(0);
  const [rate, setRate] = useState(1);
  const [error, setError] = useState("");
  const playingRef = useRef(false);
  const rateRef = useRef(1);
  const voices = useRef<Map<string, SpeechSynthesisVoice | null>>(new Map());

  useEffect(() => {
    if (!("speechSynthesis" in window)) {
      setSupported(false);
      return;
    }
    const load = () => (voices.current = pickVoices(script.map((l) => l.speaker || "NARRATOR")));
    load();
    window.speechSynthesis.addEventListener("voiceschanged", load);
    return () => {
      window.speechSynthesis.removeEventListener("voiceschanged", load);
      playingRef.current = false;
      window.speechSynthesis.cancel();
    };
  }, [script]);

  const speakFrom = useCallback(
    (i: number) => {
      window.speechSynthesis.cancel();
      if (i >= script.length) {
        playingRef.current = false;
        setPlaying(false);
        onLine(-1);
        setIndex(0);
        return;
      }
      setIndex(i);
      onLine(i);
      const line = script[i];
      const u = new SpeechSynthesisUtterance(line.text);
      const v = voices.current.get(line.speaker || "NARRATOR");
      if (v) {
        u.voice = v;
        u.lang = v.lang;
      } else u.lang = "en-GB";
      u.rate = 0.95 * rateRef.current;
      u.onend = () => {
        if (playingRef.current) setTimeout(() => playingRef.current && speakFrom(i + 1), 350);
      };
      u.onerror = (e) => {
        if (e.error === "interrupted" || e.error === "canceled") return;
        playingRef.current = false;
        setPlaying(false);
        setError("Your browser couldn't read the script aloud. Open the audioscript below to read it instead.");
      };
      window.speechSynthesis.speak(u);
    },
    [script, onLine],
  );

  useImperativeHandle(ref, () => ({
    seekLine: (i) => {
      setIndex(i);
      onLine(i);
      if (playingRef.current) speakFrom(i);
    },
  }));

  const toggle = () => {
    if (playingRef.current) {
      playingRef.current = false;
      setPlaying(false);
      window.speechSynthesis.cancel();
    } else {
      setError("");
      playingRef.current = true;
      setPlaying(true);
      speakFrom(index);
    }
  };
  const jump = (d: number) => {
    const i = Math.max(0, Math.min(script.length - 1, index + d));
    setIndex(i);
    onLine(i);
    if (playingRef.current) speakFrom(i);
  };

  if (!supported) return <p className="ielts-error">Your browser can&apos;t read the script aloud. Read the audioscript below instead.</p>;
  return (
    <div className="ia-player ia-voice">
      <button className="ia-play" onClick={toggle} aria-label={playing ? "Pause" : "Play"}>
        <Icon name={playing ? "pause" : "play"} size={20} />
      </button>
      <div className="ia-voice-bar" aria-hidden="true">
        <span style={{ width: `${script.length ? (index / script.length) * 100 : 0}%` }} />
      </div>
      <span className="ia-time">
        Line {Math.min(index + 1, script.length)} / {script.length}
      </span>
      <div className="ia-tools">
        <button className="ielts-icon-btn" onClick={() => jump(-1)} aria-label="Previous line" title="Previous line">
          <Icon name="back10" size={17} />
        </button>
        <button className="ielts-icon-btn" onClick={() => jump(1)} aria-label="Next line" title="Next line">
          <Icon name="fwd10" size={17} />
        </button>
        <select
          className="ia-speed"
          value={rate}
          onChange={(e) => {
            setRate(Number(e.target.value));
            rateRef.current = Number(e.target.value);
          }}
          aria-label="Playback speed"
        >
          {speeds.map((s) => (
            <option key={s} value={s}>
              {s}x
            </option>
          ))}
        </select>
        <Hint hint={hint} />
      </div>
      <p className="ia-note">No studio recording for this part yet: a computer voice reads the script. Use headphones and don&apos;t look at the script.</p>
      {error && <p className="ielts-error ia-note">{error}</p>}
    </div>
  );
});

// ---- Audioscript ----

const speakerClass = (s: string) => {
  let h = 0;
  for (const c of s) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return `sp-${h % 4}`;
};

export function Audioscript({
  script,
  current,
  guide,
  guided,
  onPick,
}: {
  script: ScriptLine[];
  current: number;
  guide?: Record<string, GuideRef>;
  guided: boolean;
  onPick: (i: number) => void;
}) {
  const ranges = guided ? guideRanges(guide, script.map((l) => l.text)) : {};
  const active = useRef<HTMLLIElement>(null);
  useEffect(() => {
    active.current?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }, [current]);
  return (
    <ol className="ia-script">
      {script.map((l, i) => (
        <li key={i} ref={i === current ? active : undefined} className={i === current ? "now" : ""}>
          <button className="ia-line-btn" onClick={() => onPick(i)} aria-label={`Play from line ${i + 1}`}>
            {l.speaker ? <b className={`ia-speaker ${speakerClass(l.speaker)}`}>{l.speaker}:</b> : null}
          </button>{" "}
          <span>
            <MarkedText text={l.text} marks={(ranges[i] ?? []).map((r) => ({ start: r.start, end: r.end, cls: "ir-guide", marker: String(r.n) }))} />
          </span>
        </li>
      ))}
    </ol>
  );
}
