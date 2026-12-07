import { auth } from "@/auth";

// Optimistic gate for signed-in pages. The Go API checks every request on its
// own, so this only spares a signed-out visitor an empty page.
export default auth((req) => {
  if (!req.auth) {
    const url = new URL("/signin", req.nextUrl.origin);
    url.searchParams.set("next", req.nextUrl.pathname + req.nextUrl.search);
    return Response.redirect(url);
  }
});

export const config = {
  matcher: ["/dashboard/:path*", "/dsa/:path*", "/aptitude/:path*", "/core-cs/:path*", "/problems/:path*", "/interview/:path*", "/resume/:path*"],
};
