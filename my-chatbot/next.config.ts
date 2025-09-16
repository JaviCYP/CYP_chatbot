import type { NextConfig } from "next"

const nextConfig: NextConfig = {
  output: "export",
  devIndicators: {
    buildActivityPosition: "bottom-right",
  },
  allowedDevOrigins: ["https://f5d5-37-222-244-6.ngrok-free.app"],
}

export default nextConfig
