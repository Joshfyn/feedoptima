import { copyFileSync } from "node:fs";
import { build } from "esbuild";

await build({
  entryPoints: { app: "src/main.ts" },
  outdir: "dist",
  bundle: true,
  minify: true,
  target: "es2022",
  logLevel: "warning",
});
copyFileSync("index.html", "dist/index.html");
