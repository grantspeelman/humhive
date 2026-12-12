// Launches both Playwright browsers for `rake sandbox:smoke`
// (rakelib/lib/humhive/sandbox_smoke_test.rb): the spike scripts use full
// Chromium in new headless mode (channel "chromium"); the default headless
// launch uses the headless shell. Each loads a page and prints its version;
// any failure exits 1.
// require("playwright") resolves through ~/.node_modules, which the kit's
// setup.sh links to mise's Playwright package.
const { chromium } = require("playwright");

(async () => {
  for (const opts of [{}, { channel: "chromium" }]) {
    const b = await chromium.launch(opts);
    const p = await b.newPage();
    await p.goto("data:text/html,<title>ok</title>");
    if ((await p.title()) !== "ok") throw new Error("page did not load");
    console.log("  " + (opts.channel || "headless shell") + " " + b.version());
    await b.close();
  }
})().catch((e) => { console.error(e); process.exit(1); });
