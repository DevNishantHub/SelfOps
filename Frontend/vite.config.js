import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";

export default defineConfig(({ mode }) => {
  const { BACKEND_URL } = loadEnv(mode, process.cwd(), "BACKEND_");
  const target = BACKEND_URL || "http://127.0.0.1:8080";
  return {
    plugins: [react(), tailwindcss()],
    server: {
      proxy: {
        "^/(auth|account|habtrack|fintrack|chat|health)(/|$)": { target, changeOrigin: true },
      },
    },
    test: {
      environment: "jsdom",
      include: ["src/**/*.test.{js,jsx}"],
      setupFiles: ["src/test-setup.js"],
    },
  };
});
