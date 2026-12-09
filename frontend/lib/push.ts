import "server-only";

export type FirebaseWebConfig = {
  apiKey: string;
  authDomain: string;
  projectId: string;
  storageBucket: string;
  messagingSenderId: string;
  appId: string;
};

export type PushConfig = { firebase: FirebaseWebConfig; vapidKey: string };

/** Firebase web config from the server environment, or null when push isn't set up. */
export function getPushConfig(): PushConfig | null {
  const firebase = {
    apiKey: process.env.FIREBASE_API_KEY ?? "",
    authDomain: process.env.FIREBASE_AUTH_DOMAIN ?? "",
    projectId: process.env.FIREBASE_PROJECT_ID ?? "",
    storageBucket: process.env.FIREBASE_STORAGE_BUCKET ?? "",
    messagingSenderId: process.env.FIREBASE_MESSAGING_SENDER_ID ?? "",
    appId: process.env.FIREBASE_APP_ID ?? "",
  };
  if (!firebase.apiKey || !firebase.projectId || !firebase.messagingSenderId || !firebase.appId) return null;
  return { firebase, vapidKey: process.env.FIREBASE_VAPID_KEY ?? "" };
}
