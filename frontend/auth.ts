import NextAuth from "next-auth";
import Google from "next-auth/providers/google";

// NextAuth only performs the Google sign-in. Once Google has verified who the
// person is, /admin/google asks the Go API to start a normal admin session
// (stored in PostgreSQL) and the short-lived NextAuth cookie is discarded.

/** True when Google sign-in has been configured on the server. */
export const googleEnabled = Boolean(process.env.AUTH_GOOGLE_ID && process.env.AUTH_GOOGLE_SECRET && process.env.AUTH_SECRET);

export const { handlers, auth, signIn } = NextAuth({
  providers: [Google({ authorization: { params: { prompt: "select_account" } } })],
  session: { strategy: "jwt", maxAge: 10 * 60 },
  trustHost: true,
  pages: { signIn: "/admin/login", error: "/admin/login" },
  callbacks: {
    signIn({ account, profile }) {
      return account?.provider === "google" && profile?.email_verified === true;
    },
    jwt({ token, profile }) {
      if (profile) {
        token.email = profile.email;
        token.googleSub = profile.sub;
        token.emailVerified = profile.email_verified === true;
      }
      return token;
    },
    session({ session, token }) {
      return Object.assign(session, { googleSub: token.googleSub, emailVerified: token.emailVerified });
    },
  },
});
