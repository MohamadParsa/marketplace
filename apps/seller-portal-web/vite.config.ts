import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  resolve: { dedupe: ["react", "react-dom"] },
  server: { proxy: { "/seller": "http://127.0.0.1:8080" } },
  build: {
    outDir: "build",
  },
});
