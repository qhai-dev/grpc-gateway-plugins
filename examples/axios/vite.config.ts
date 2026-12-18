import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { mockApiPlugin } from "./mock-api.ts";

export default defineConfig({
  plugins: [react(), mockApiPlugin()],
});
