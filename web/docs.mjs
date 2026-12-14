import { copyFile } from "node:fs/promises";
for (const file of [
  "swagger-ui-bundle.js",
  "swagger-ui.css",
  "LICENSE",
  "NOTICE",
  "swagger-ui-bundle.js.LICENSE.txt",
]) {
  await copyFile("node_modules/swagger-ui-dist/" + file, "dist/docs/" + file);
}
await copyFile("../docs/openapi.yaml", "dist/docs/openapi.yaml");
