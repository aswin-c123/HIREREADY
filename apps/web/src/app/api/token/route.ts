import { SignJWT } from "jose";
import { auth } from "@/auth";

const TTL = 300; // seconds

/**
 * Mints a short-lived token the browser sends to the Go API. Claims must
 * match what Go verifies: HS256, issuer hireready-web, audience hireready-api.
 */
export async function GET() {
  const session = await auth();
  const uid = session?.user?.id;
  if (!uid) {
    return Response.json({ error: { code: "unauthenticated", message: "Sign in to continue" } }, { status: 401 });
  }
  const now = Math.floor(Date.now() / 1000);
  const exp = now + TTL;
  const token = await new SignJWT({})
    .setProtectedHeader({ alg: "HS256", typ: "JWT" })
    .setIssuer("hireready-web")
    .setAudience("hireready-api")
    .setSubject(uid)
    .setIssuedAt(now)
    .setExpirationTime(exp)
    .sign(new TextEncoder().encode(process.env.API_JWT_SECRET));
  return Response.json({ token, expires_at: exp }, { headers: { "Cache-Control": "no-store" } });
}
