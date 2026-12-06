import path from "node:path";
import { loadEnvConfig } from "@next/env";
import type { NextConfig } from "next";

// One .env at the repo root serves the API, the runner and this app.
// forceReload: Next has already loaded (and cached) apps/web, which has no .env.
loadEnvConfig(path.resolve(process.cwd(), "../.."), process.env.NODE_ENV !== "production", console, true);

const voiceOrigin = process.env.VOICE_INTERNAL_URL ?? "http://localhost:8100";
const apiOrigin = process.env.API_INTERNAL_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  reactCompiler: true,
  // production image (apps/web/Dockerfile) runs the self-contained server
  output: "standalone",
  // the dev badge sits bottom-left, on top of the sidebar sign-out button
  devIndicators: false,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  // The browser talks to Go through this origin, so there is no CORS and the
  // Go API never needs to be public. Only /api/v1 goes to Go: /api/auth and
  // /api/token belong to this app.
  async rewrites() {
    return [
      { source: "/api/v1/:path*", destination: `${apiOrigin}/api/v1/:path*` },
      // speech to text and text to speech for the mock interview
      { source: "/voice/:path*", destination: `${voiceOrigin}/:path*` },
    ];
  },
};

export default nextConfig;
