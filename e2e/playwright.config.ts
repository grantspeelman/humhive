// Playwright runs the store page's end-to-end tests against the e2e build
// of humhive (`go build -tags e2e`, D29 in plans/first-workflow-skeleton.md),
// which serves on a local fake tailnet over HTTPS on 127.0.0.1. Run them
// with `rake e2e`, which builds the page and that binary and sets the
// variables below.
import { defineConfig, devices } from '@playwright/test';

// The e2e humhive binary, and a fresh directory for its data.
const bin = process.env.HUMHIVE_E2E_BIN;
const home = process.env.HUMHIVE_E2E_HOME;
if (!bin || !home) {
  throw new Error('Run these tests with `rake e2e`, which sets HUMHIVE_E2E_BIN and HUMHIVE_E2E_HOME.');
}

export default defineConfig({
  testDir: 'tests',
  forbidOnly: !!process.env.CI,
  retries: 0,
  // One store for every test, so they run one at a time.
  workers: 1,
  reporter: 'list',
  use: {
    // The local tailnet's certificate is httptest's self-signed one.
    ignoreHTTPSErrors: true,
    trace: 'off',
  },
  // Chromium for the laptop, WebKit for the iPhone's Safari.
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
    { name: 'webkit', use: { ...devices['iPhone 15'] } },
  ],
  webServer: {
    // Port 0: the store and the local tailnet each take a free port. The
    // store page's address, from the line `humhive serve` prints once it
    // has joined the local tailnet, goes into process.env.HUMHIVE_STORE.
    command: `"${bin}" serve --listen 127.0.0.1:0`,
    env: {
      HOME: home,
      XDG_DATA_HOME: `${home}/data`,
      XDG_STATE_HOME: `${home}/state`,
    },
    wait: { stderr: /the store page is at (?<humhive_store>https:\/\/127\.0\.0\.1:\d+\/)/ },
    stdout: 'pipe',
    stderr: 'pipe',
    timeout: 30_000,
  },
});
