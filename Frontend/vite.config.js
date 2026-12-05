import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      "/auth/": "http://127.0.0.1:8080",
      "/habtrack/": "http://127.0.0.1:8080",
    },
  },
});
