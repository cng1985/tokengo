import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { createHash } from "node:crypto";
import {
  mkdirSync,
  copyFileSync,
  readFileSync,
  writeFileSync,
  mkdtempSync,
  chmodSync,
} from "node:fs";
import { join } from "node:path";
process.chdir(fileURLToPath(new URL("../", import.meta.url)));
const [version = "dev", targets = "linux/amd64"] = process.argv.slice(2);
if (!/^[\w.-]+$/.test(version)) throw Error("Invalid version");
const pkg = "github.com/cng1985/tokengo/internal/app";
const commit = execFileSync("git", ["rev-parse", "HEAD"], {
  encoding: "utf8",
}).trim();
const built = new Date().toISOString();
mkdirSync("release", { recursive: true });
for (const target of targets.split(",")) {
  if (!["windows/amd64", "linux/amd64", "linux/arm64"].includes(target))
    throw Error("Unknown target");
  const [GOOS, GOARCH] = target.split("/");
  const dir = mkdtempSync(
    "release/tokengo-" + version + "-" + GOOS + "-" + GOARCH + "-",
  );
  const exe = GOOS === "windows" ? "tokengo.exe" : "tokengo";
  const files = [exe, "VERSION", "README.md"];
  writeFileSync(
    join(dir, "VERSION"),
    [version, target, commit, built].join("\n") + "\n",
  );
  copyFileSync("README.md", join(dir, "README.md"));
  execFileSync(
    "go",
    [
      "build",
      "-trimpath",
      "-tags",
      "nomsgpack",
      "-ldflags",
      `-s -w -X ${pkg}.Version=${version} -X ${pkg}.Commit=${commit} -X ${pkg}.Built=${built}`,
      "-o",
      join(dir, exe),
      "./cmd/server",
    ],
    {
      env: { ...process.env, CGO_ENABLED: "0", GOOS, GOARCH },
      stdio: "inherit",
    },
  );
  mkdirSync(join(dir, "configs"));
  for (const name of [
    "application.yaml",
    "application-dev.yaml",
    "application-pro.yaml",
  ]) {
    const file = "configs/" + name;
    const text = readFileSync(file, "utf8");
    if (/^\s*(dsn|password|secret|token|api_key)\s*:/im.test(text))
      throw Error("Refusing configuration with credentials");
    writeFileSync(join(dir, file), text);
    files.push(file);
  }
  if (GOOS === "linux")
    for (const file of ["tokengo.sh", "install-linux.sh"]) {
      copyFileSync("scripts/" + file, join(dir, file));
      chmodSync(join(dir, file), 0o755);
      files.push(file);
    }
  writeFileSync(
    join(dir, "SHA256SUMS"),
    files
      .map(
        (f) =>
          createHash("sha256")
            .update(readFileSync(join(dir, f)))
            .digest("hex") +
          "  " +
          f +
          "\n",
      )
      .join(""),
  );
  execFileSync("tar", ["-czf", dir + ".tar.gz", "-C", dir, "."]);
  console.log(dir);
}
