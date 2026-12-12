"use client";

import { useCallback, useEffect, useRef, useState } from "react";

// Minimal typings for the Web Speech API (not in TypeScript's DOM lib everywhere).
type SpeechResult = { isFinal: boolean; 0: { transcript: string } };
type SpeechEvent = { resultIndex: number; results: ArrayLike<SpeechResult> };
type Recognition = {
  lang: string;
  continuous: boolean;
  interimResults: boolean;
  onresult: ((e: SpeechEvent) => void) | null;
  onerror: ((e: { error: string }) => void) | null;
  onend: (() => void) | null;
  start: () => void;
  stop: () => void;
};

function recognitionCtor(): (new () => Recognition) | null {
  if (typeof window === "undefined") return null;
  const w = window as unknown as { SpeechRecognition?: new () => Recognition; webkitSpeechRecognition?: new () => Recognition };
  return w.SpeechRecognition ?? w.webkitSpeechRecognition ?? null;
}

/** Speech-to-text. `listen(base)` appends what is said to `base`, reporting through onText. */
export function useDictation(onText: (text: string) => void) {
  const [supported, setSupported] = useState(false);
  const [listening, setListening] = useState(false);
  const [error, setError] = useState("");
  const rec = useRef<Recognition | null>(null);
  const wanted = useRef(false);
  const cb = useRef(onText);
  cb.current = onText;

  useEffect(() => setSupported(recognitionCtor() !== null), []);

  const stop = useCallback(() => {
    wanted.current = false;
    rec.current?.stop();
    setListening(false);
  }, []);

  const listen = useCallback((base: string) => {
    const Ctor = recognitionCtor();
    if (!Ctor) return;
    setError("");
    let committed = base.trim();
    const start = () => {
      const r = new Ctor();
      r.lang = "en-IN";
      r.continuous = true;
      r.interimResults = true;
      r.onresult = (e) => {
        let interim = "";
        for (let i = e.resultIndex; i < e.results.length; i++) {
          const res = e.results[i];
          const t = res[0].transcript.trim();
          if (res.isFinal) committed = (committed + " " + t).trim();
          else interim += " " + t;
        }
        cb.current((committed + interim).trim());
      };
      r.onerror = (e) => {
        if (e.error === "not-allowed" || e.error === "service-not-allowed") {
          wanted.current = false;
          setError("Microphone access was blocked. Allow it in your browser, or type your answer.");
        } else if (e.error === "network") {
          wanted.current = false;
          setError("Speech recognition needs an internet connection. You can type your answer instead.");
        }
      };
      // Browsers stop after a pause; restart while the student is still answering.
      r.onend = () => {
        if (wanted.current) {
          try {
            start();
          } catch {
            setListening(false);
          }
        } else setListening(false);
      };
      rec.current = r;
      r.start();
    };
    wanted.current = true;
    try {
      start();
      setListening(true);
    } catch {
      setError("Couldn't start the microphone. You can type your answer instead.");
    }
  }, []);

  useEffect(() => () => {
    wanted.current = false;
    rec.current?.stop();
  }, []);

  return { supported, listening, error, listen, stop };
}

/** Reads text aloud with the browser's voice, if available. */
export function speak(text: string, onEnd?: () => void) {
  if (typeof window === "undefined" || !("speechSynthesis" in window)) return false;
  window.speechSynthesis.cancel();
  const u = new SpeechSynthesisUtterance(text);
  const voices = window.speechSynthesis.getVoices();
  u.voice = voices.find((v) => v.lang === "en-GB") ?? voices.find((v) => v.lang.startsWith("en")) ?? null;
  u.rate = 0.95;
  if (onEnd) {
    // Without voices (or if speech fails) there is no "end": report it anyway,
    // so callers waiting for the question to finish don't get stuck.
    let done = false;
    const finish = () => {
      if (!done) {
        done = true;
        onEnd();
      }
    };
    u.onend = finish;
    u.onerror = finish;
  }
  window.speechSynthesis.speak(u);
  return true;
}

export function stopSpeaking() {
  if (typeof window !== "undefined" && "speechSynthesis" in window) window.speechSynthesis.cancel();
}
