// Copies the browser voice-detector files (Silero model, its audio worklet and the ONNX runtime) into public/vad,
// so the interview room loads them from our own origin. Runs before `dev` and `build`. Safe to run again.
import { copyFileSync, existsSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const out = join(root, "public", "vad");
const vad = join(root, "node_modules", "@ricky0123", "vad-web", "dist");
const ort = join(root, "node_modules", "onnxruntime-web", "dist");

const files = [
  [vad, "bundle.min.js"],
  [vad, "vad.worklet.bundle.min.js"],
  [vad, "silero_vad_v5.onnx"],
  [ort, "ort.wasm.min.js"],
  [ort, "ort-wasm-simd-threaded.wasm"],
  [ort, "ort-wasm-simd-threaded.mjs"],
];

mkdirSync(out, { recursive: true });
for (const [dir, name] of files) {
  const from = join(dir, name);
  if (!existsSync(from)) {
    console.error(`copy-vad: missing ${from}. Run npm install in apps/web.`);
    process.exit(1);
  }
  copyFileSync(from, join(out, name));
}
console.log(`copy-vad: ${files.length} files in public/vad`);
