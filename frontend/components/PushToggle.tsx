"use client";

import { useEffect, useState } from "react";
import type { PushConfig } from "@/lib/push";
import Icon from "./Icon";

type State = "loading" | "unsupported" | "off" | "on" | "blocked" | "busy";
const STORAGE_KEY = "kansas-push-token";

async function messaging(config: PushConfig) {
  const [{ initializeApp, getApps }, m] = await Promise.all([import("firebase/app"), import("firebase/messaging")]);
  const app = getApps()[0] ?? initializeApp(config.firebase);
  return { m, messaging: m.getMessaging(app) };
}

/** "Get notified" button: lets visitors opt in to browser push notifications. */
export default function PushToggle({ config }: { config: PushConfig }) {
  const [state, setState] = useState<State>("loading");
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    (async () => {
      // The browser's own check, so Firebase is only downloaded once someone uses notifications.
      const supported = window.isSecureContext && "Notification" in window && "serviceWorker" in navigator && "PushManager" in window && "indexedDB" in window;
      if (!supported) {
        if (!cancelled) setState("unsupported");
        return;
      }
      if (cancelled) return;
      if (Notification.permission === "denied") setState("blocked");
      else setState(Notification.permission === "granted" && localStorage.getItem(STORAGE_KEY) ? "on" : "off");
    })().catch(() => !cancelled && setState("unsupported"));
    return () => {
      cancelled = true;
    };
  }, []);

  // Show notifications that arrive while this page is open.
  useEffect(() => {
    if (state !== "on") return;
    let unsubscribe: (() => void) | undefined;
    messaging(config)
      .then(({ m, messaging }) => {
        unsubscribe = m.onMessage(messaging, async (payload) => {
          const reg = await navigator.serviceWorker.getRegistration("/");
          const n = payload.notification ?? {};
          reg?.showNotification(n.title ?? "Kansas Study Consulting", {
            body: n.body,
            icon: "/notification-icon.png",
            data: { siteLink: payload.fcmOptions?.link ?? payload.data?.link ?? "/" },
          });
        });
      })
      .catch(() => {});
    return () => unsubscribe?.();
  }, [state, config]);

  async function turnOn() {
    setError("");
    setState("busy");
    try {
      const permission = await Notification.requestPermission();
      if (permission !== "granted") {
        setState(permission === "denied" ? "blocked" : "off");
        return;
      }
      const registration = await navigator.serviceWorker.register("/firebase-messaging-sw.js", { scope: "/" });
      await navigator.serviceWorker.ready;
      const { m, messaging: msg } = await messaging(config);
      const token = await m.getToken(msg, { serviceWorkerRegistration: registration, ...(config.vapidKey ? { vapidKey: config.vapidKey } : {}) });
      const res = await fetch("/api/push/subscribe", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ token }),
      });
      if (!res.ok) throw new Error("subscribe failed");
      localStorage.setItem(STORAGE_KEY, token);
      setState("on");
    } catch {
      setError("Couldn't turn on notifications. Please try again.");
      setState("off");
    }
  }

  async function turnOff() {
    setError("");
    setState("busy");
    const token = localStorage.getItem(STORAGE_KEY);
    try {
      const { m, messaging: msg } = await messaging(config);
      await m.deleteToken(msg).catch(() => false);
      if (token) {
        await fetch("/api/push/unsubscribe", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ token }),
        });
      }
    } finally {
      localStorage.removeItem(STORAGE_KEY);
      setState("off");
    }
  }

  if (state === "loading" || state === "unsupported") return null;
  return (
    <div className="push-toggle">
      {state === "on" ? (
        <p className="push-on">
          <Icon name="bell" size={16} /> Notifications are on.{" "}
          <button type="button" className="link-btn" onClick={turnOff}>
            Turn off
          </button>
        </p>
      ) : state === "blocked" ? (
        <p className="push-note">
          <Icon name="bell" size={16} /> Notifications are blocked for this site. Allow them in your browser&apos;s site settings to get updates.
        </p>
      ) : (
        <button type="button" className="btn btn-outline-light" onClick={turnOn} disabled={state === "busy"}>
          <Icon name="bell" size={16} /> {state === "busy" ? "Turning on…" : "Get notified on this device"}
        </button>
      )}
      {error && <p className="push-note" role="alert">{error}</p>}
    </div>
  );
}
