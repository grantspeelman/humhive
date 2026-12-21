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
  // Chromium for the laptop, WebKit for the iPhone's Safari. The login
  // test logs its store in once, so it runs in Chromium only: the laptop is
  // where the owner logs in.
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
    { name: 'webkit', use: { ...devices['iPhone 15'] }, testIgnore: 'login.spec.ts' },
  ],
  webServer: [
    {
      // Port 0: the store and the local tailnet each take a free port. The
      // addresses come from the lines `humhive serve` prints as it starts:
      // its loopback listener's, which goes into
      // process.env.HUMHIVE_LOOPBACK, then, once it has joined the local
      // tailnet, the store page's, which goes into process.env.HUMHIVE_STORE.
      // The line after that gives the address where every caller is a
      // family member, Sam, rather than the owner (fake.LocalTailnet), which
      // goes into process.env.HUMHIVE_FAMILY_STORE.
      //
      // Each app's port is opened later, when the app is deployed, and its
      // line, with Sam's address of it, comes then; so the output is also
      // copied to a log file, serve.log in HUMHIVE_E2E_HOME, which the tests
      // read (samsAddress in tests/store.ts). It's all on stdout, as the
      // copy goes through a pipe.
      command: `"${bin}" serve --listen 127.0.0.1:0 2>&1 | tee "${home}/serve.log"`,
      env: {
        HOME: home,
        XDG_DATA_HOME: `${home}/data`,
        XDG_STATE_HOME: `${home}/state`,
      },
      wait: {
        stdout:
          /serving on (?<humhive_loopback>http:\/\/localhost:\d+)[^]*the store page is at (?<humhive_store>https:\/\/127\.0\.0\.1:\d+\/)\n.*a family member, Sam, has the store page at (?<humhive_family_store>https:\/\/127\.0\.0\.1:\d+\/)/,
      },
      stdout: 'pipe',
      stderr: 'pipe',
      timeout: 30_000,
    },
    {
      // A second store, for the login test (login.spec.ts), that waits for
      // a login on the e2e build's fake login page before it joins (D40).
      // Until then it's only on its --listen address, so the test uses the
      // localhost store page, whose address goes into
      // process.env.HUMHIVE_LOGIN_STORE.
      command: `"${bin}" serve --listen 127.0.0.1:0`,
      env: {
        HOME: `${home}/login`,
        XDG_DATA_HOME: `${home}/login/data`,
        XDG_STATE_HOME: `${home}/login/state`,
        HUMHIVE_E2E_LOGIN: '1',
      },
      wait: { stderr: /serving on (?<humhive_login_store>http:\/\/localhost:\d+)/ },
      stdout: 'pipe',
      stderr: 'pipe',
      timeout: 30_000,
    },
  ],
});
