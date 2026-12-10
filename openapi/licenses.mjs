import { readdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

const [modules, output] = process.argv.slice(2);
const notices = [];

async function collect(directory) {
  const entries = await readdir(directory, { withFileTypes: true });
  for (const entry of entries) {
    if (!entry.isDirectory() || entry.name.startsWith(".")) continue;
    const path = join(directory, entry.name);
    if (entry.name.startsWith("@")) {
      await collect(path);
      continue;
    }
    const manifest = JSON.parse(await readFile(join(path, "package.json"), "utf8"));
    const files = await readdir(path);
    const licenses = files.filter((name) => /^(licen[cs]e|notice|copying)(\.|$)/i.test(name));
    notices.push(`${manifest.name}@${manifest.version} — ${manifest.license || "license not declared"}`);
    for (const name of licenses) notices.push(await readFile(join(path, name), "utf8"));
    if (files.includes("node_modules")) await collect(join(path, "node_modules"));
  }
}

await collect(modules);
await writeFile(output, notices.join("\n\n---\n\n") + "\n");
