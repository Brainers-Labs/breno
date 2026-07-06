export interface Env {
  API_URL: string;
  APP_ENV: string;
  VERSION: string;
}

// Typed environment configuration loader to isolate process.env reads
export const env: Env = {
  API_URL: process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1",
  APP_ENV: process.env.NODE_ENV || "development",
  VERSION: "1.0.0",
};
