import { defineConfig } from "vite";

export default defineConfig({
  build: {
    // This build only ever runs where WebUSB exists, which is current Chromium.
    // Down-levelling to the default browser targets buys nothing and breaks
    // top-level await in the WASM bootstrap.
    target: "esnext",
  },
});
