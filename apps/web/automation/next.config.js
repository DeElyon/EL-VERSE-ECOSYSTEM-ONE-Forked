/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  async headers() {
    return require("../../../packages/shared-config/next-security-headers")();
  },
  transpilePackages: ["@elverse/shared-ui", "@elverse/shared-types", "@elverse/shared-api", "@elverse/pwa"]
};

module.exports = nextConfig;
