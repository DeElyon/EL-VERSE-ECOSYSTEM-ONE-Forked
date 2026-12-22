/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  transpilePackages: [
    "@elverse/shared-ui",
    "@elverse/shared-types",
    "@elverse/shared-api",
    "@elverse/shared-supabase",
    "@elverse/pwa"
  ],
  async headers() {
    return require("../../../packages/shared-config/next-security-headers")();
  }
};

module.exports = nextConfig;
