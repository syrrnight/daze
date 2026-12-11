import { cp, mkdir, readdir, rm } from "node:fs/promises";
import { dirname, join, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(fileURLToPath(import.meta.url));
const output = resolve(root, "dist");
if (output !== resolve(root, "dist") || !output.startsWith(`${root}${sep}`)) {
  throw new Error("Refusing to build outside the website directory.");
}

const excluded = new Set(["api", "test", "dist", "dist-check", ".wrangler", ".assetsignore", "worker.js", "wrangler.jsonc", "vercel.json", "build.mjs"]);
await rm(output, { recursive: true, force: true });
await mkdir(output, { recursive: true });

async function copyAssets(source, target) {
  for (const entry of await readdir(source, { withFileTypes: true })) {
    if (excluded.has(entry.name)) continue;
    const from = join(source, entry.name);
    const to = join(target, entry.name);
    if (entry.isDirectory()) {
      await mkdir(to, { recursive: true });
      await copyAssets(from, to);
    } else if (entry.isFile()) {
      await cp(from, to);
    }
  }
}

await copyAssets(root, output);
console.log(`Built static daze site assets in ${output}`);
