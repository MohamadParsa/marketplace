import { createReadStream, cpSync, statSync } from "node:fs";
import { dirname, extname, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";
const guides = fileURLToPath(new URL("../../docs/user-guides/", import.meta.url));
export function userGuides() {
  const types = { ".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp", ".svg": "image/svg+xml", ".woff2": "font/woff2", ".woff": "font/woff", ".ttf": "font/ttf" };
  return {
    name: "cherriva-user-guides",
    configureServer(server) {
      server.middlewares.use("/guides", (req, res, next) => {
        const path = resolve(guides, "." + (req.url?.split("?")[0] ?? "/"));
        const type = types[extname(path)];
        if (!type || !path.startsWith(resolve(guides) + sep) || !statSync(path, { throwIfNoEntry: false })?.isFile()) return next();
        res.setHeader("Content-Type", type);
        createReadStream(path).pipe(res);
      });
    },
    writeBundle(output) {
      const folder = output.dir ?? dirname(output.file ?? "build/index.html");
      cpSync(guides, resolve(folder, "guides"), { recursive: true });
    },
  };
}
