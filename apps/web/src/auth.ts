import NextAuth, { CredentialsSignin } from "next-auth";
import Credentials from "next-auth/providers/credentials";

const apiOrigin = process.env.API_INTERNAL_URL ?? "http://localhost:8080";

class RateLimited extends CredentialsSignin {
  code = "rate_limited";
}

/** Server-to-server call to the Go API's internal auth routes. */
export async function internalAuth(path: "login" | "register", body: unknown) {
  return fetch(`${apiOrigin}/api/v1/auth/${path}`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Internal-Auth": process.env.API_JWT_SECRET ?? "",
    },
    body: JSON.stringify(body),
    cache: "no-store",
  });
}

// Google sign-in is planned: the button is shown but disabled until
// AUTH_GOOGLE_ID and AUTH_GOOGLE_SECRET are set and the Go side can link
// Google accounts.
export const googleReady = false;

export const { handlers, auth, signIn, signOut } = NextAuth({
  trustHost: true,
  session: { strategy: "jwt", maxAge: 60 * 60 * 24 * 14 },
  pages: { signIn: "/signin" },
  providers: [
    Credentials({
      credentials: { email: {}, password: {} },
      async authorize(c) {
        const email = typeof c?.email === "string" ? c.email : "";
        const password = typeof c?.password === "string" ? c.password : "";
        if (!email || !password) return null;
        const res = await internalAuth("login", { email, password });
        if (res.status === 429) throw new RateLimited();
        if (!res.ok) return null;
        const { user } = (await res.json()) as { user: { id: string; email: string; name: string } };
        return { id: user.id, email: user.email, name: user.name };
      },
    }),
  ],
  callbacks: {
    jwt({ token, user }) {
      if (user?.id) token.uid = user.id;
      return token;
    },
    session({ session, token }) {
      if (typeof token.uid === "string") session.user.id = token.uid;
      return session;
    },
  },
});
