/** @type {import("next").NextConfig} */
module.exports = {
  reactStrictMode: true,
  transpilePackages: ["@elverse/pwa"],
  experimental: { cpus: 1 },
  async headers() {
    return require("../../../packages/shared-config/next-security-headers")();
  },
};
