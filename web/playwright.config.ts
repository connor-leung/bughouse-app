import { defineConfig, devices } from '@playwright/test';

// Starts the Go game server and the Next.js dev server, then drives Chromium.
// Ports can be overridden so a local dev setup on 3000/3001 isn't disturbed.
const WEB_PORT = Number(process.env.E2E_WEB_PORT ?? 3000);
const SERVER_PORT = Number(process.env.E2E_SERVER_PORT ?? 3001);

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: `http://localhost:${WEB_PORT}`,
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: [
    {
      command: 'go run ./cmd/server',
      cwd: '../server',
      url: `http://localhost:${SERVER_PORT}/health`,
      env: { PORT: String(SERVER_PORT), WS_SECRET: '' },
      reuseExistingServer: !process.env.CI,
      stdout: 'ignore',
      stderr: 'ignore', // Go's log package writes every message here
      timeout: 120_000,
    },
    {
      command: `npm run dev -- --port ${WEB_PORT}`,
      url: `http://localhost:${WEB_PORT}`,
      env: { NEXT_PUBLIC_SERVER_URL: `http://localhost:${SERVER_PORT}`, WS_SECRET: '' },
      reuseExistingServer: !process.env.CI,
      stdout: 'ignore',
      timeout: 180_000,
    },
  ],
});
