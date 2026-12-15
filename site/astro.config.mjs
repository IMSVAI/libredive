import { defineConfig } from "astro/config";

// A static site: every page is HTML built ahead of time, in English at /
// and Korean at /ko/. Nothing calls a server.
export default defineConfig({
  site: "https://libredive.imsv.co.kr",
  output: "static",
  trailingSlash: "always",
  build: { format: "directory", inlineStylesheets: "always" },
  compressHTML: true,
});
