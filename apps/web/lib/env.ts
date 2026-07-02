export interface Env {
  API_URL: string;
  HACKATHON_TOKEN: string;
  APP_ENV: string;
  VERSION: string;
}

// Typed environment configuration loader to isolate process.env reads
export const env: Env = {
  API_URL: process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1",
  HACKATHON_TOKEN: process.env.NEXT_PUBLIC_HACKATHON_TOKEN || "cb-hackathon-token-2026",
  APP_ENV: process.env.NODE_ENV || "development",
  VERSION: "1.0.0",
};
