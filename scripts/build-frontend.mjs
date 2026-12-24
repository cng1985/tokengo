import { spawnSync } from "node:child_process";
import { statSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { join } from "node:path";
const target = process.argv[2];
if (process.argv.length !== 3 || !["all", "web", "web-admin"].includes(target))
  throw Error("Expected web, web-admin or all");
for (const name of target === "all" ? ["web", "web-admin"] : [target]) {
  const cwd = fileURLToPath(new URL("../" + name + "/", import.meta.url));
  for (const args of [
    ["ci", "--no-audit", "--no-fund"],
    ["run", "build"],
  ]) {
    const r = spawnSync("npm", args, {
      cwd,
      shell: process.platform === "win32",
      stdio: "inherit",
    });
    if (r.status !== 0) process.exit(r.status ?? 1);
  }
  if (!statSync(join(cwd, "dist/index.html")).size)
    throw Error("Empty index for " + name);
}
