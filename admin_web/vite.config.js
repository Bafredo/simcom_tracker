import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
const target = process.env.API_PROXY_TARGET || "http://127.0.0.1:8080";
export default defineConfig({
  base: "./",
  plugins: [react()],
  server: {
    proxy: {
      "/activate": { target, changeOrigin: false },
      "/track/activate": {
        target,
        rewrite: (path) => path.replace(/^\/track/, ""),
        changeOrigin: false,
      },
      "/track/api": { target, changeOrigin: false },
      "/track/ws": { target, changeOrigin: false, ws: true },
      "/api": { target, changeOrigin: false },
      "/ws": { target, ws: true },
    },
  },
  build: { chunkSizeWarningLimit: 800 },
});
