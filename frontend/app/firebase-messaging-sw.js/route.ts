import { getPushConfig } from "@/lib/push";

export const dynamic = "force-dynamic";

// Must match the "firebase" package version in package.json.
const FIREBASE_VERSION = "13.4.0";

// Service worker for Firebase Cloud Messaging: shows notifications that arrive
// while the site isn't open, and opens the notification's link when clicked.
export function GET() {
  const push = getPushConfig();
  const body = push
    ? `/* Kansas website: push notifications */
importScripts("https://www.gstatic.com/firebasejs/${FIREBASE_VERSION}/firebase-app-compat.js");
importScripts("https://www.gstatic.com/firebasejs/${FIREBASE_VERSION}/firebase-messaging-compat.js");

firebase.initializeApp(${JSON.stringify(push.firebase)});
firebase.messaging();

// Notifications shown by the page itself (while it is open) carry data.siteLink.
self.addEventListener("notificationclick", (event) => {
  const link = event.notification.data && event.notification.data.siteLink;
  if (!link) return;
  event.notification.close();
  event.waitUntil(clients.openWindow(link));
});
`
    : `/* Push notifications are not configured. */\n`;
  return new Response(body, {
    headers: {
      "Content-Type": "application/javascript; charset=utf-8",
      "Cache-Control": "no-cache",
      "Service-Worker-Allowed": "/",
    },
  });
}
