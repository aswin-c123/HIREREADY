// Copies the Monaco code editor (the DSA workspace) into public/monaco/vs, so the editor loads from our own origin.
// Without this, @monaco-editor/react downloads about 900 KB from cdn.jsdelivr.net on every first visit, and the
// workspace stops working if that CDN is blocked or down. Runs before `dev` and `build`. Safe to run again.
import { cpSync, existsSync, mkdirSync, rmSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const from = join(root, "node_modules", "monaco-editor", "min", "vs");
const out = join(root, "public", "monaco", "vs");

if (!existsSync(join(from, "loader.js"))) {
  console.error(`copy-monaco: missing ${from}. Run npm install in apps/web.`);
  process.exit(1);
}
rmSync(out, { recursive: true, force: true });
mkdirSync(dirname(out), { recursive: true });
cpSync(from, out, { recursive: true });
console.log("copy-monaco: editor files in public/monaco/vs");
