import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig(({ mode }) => ({
  plugins: [react()],
  server: {
    proxy: {
      "/finance":
        loadEnv(mode, ".", "CHERRIVA_").CHERRIVA_API_PROXY ||
        "http://localhost:8080",
    },
  },
  build: { outDir: "build" },
}));
