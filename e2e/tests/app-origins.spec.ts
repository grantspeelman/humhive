import { test, expect, type APIRequestContext, type Page } from '@playwright/test';
import { deploy, emptyStore, loopback, storePage, type App } from './store';

// Each app on its own origin (the family plan's S5, ADR 0028): an app is at
// the root of a port of its own on the store's name, so the browser keeps
// each app's saved data apart from every other's, and an app's page can't
// reach the store's API. These tests are the proof of that security
// requirement until the quality suite can drive a browser (ADR 0030).

test.beforeEach(async ({ request }) => emptyStore(request));

// The apps the store lists, as the owner, who sees them all.
async function listed(request: APIRequestContext): Promise<App[]> {
  const response = await request.post(new URL('/graphql', storePage()).href, {
    headers: { 'X-Humhive': '1' },
    data: { query: '{ apps { slug name link } }' },
  });
  return (await response.json()).data.apps;
}

// What the hostile app finds when it looks for another app's data and tries
// the store's API, which it writes into its page as JSON.
type Findings = {
  // What its own localStorage has under the other app's key, and how many
  // keys it has at all.
  secret: string | null;
  keys: number;
  // Reading the other app's localStorage through an iframe of it.
  frame: string;
  // The directives of the CSP violations its page reported, by the end.
  violations: string[];
  // POSTs to /graphql on its own origin, and to the store's: the status, or
  // the error that stopped it.
  own: string;
  store: string;
  // The same POST to the store's, sent without CORS (mode: 'no-cors'),
  // which the browser, without the app's CSP, would send without the
  // X-Humhive header, hiding the answer.
  storeNoCors: string;
};

// The hostile app: on load, it looks for the secret app's saved data and
// tries to remove that app through the API, on its own origin and on the
// store's, the way a page that one of the family's apps was tricked into
// running would.
function hostileApp(name: string, secretLink: string, secretSlug: string, store: string): string {
  const removal = JSON.stringify({ query: `mutation { removeApp(slug: "${secretSlug}") { slug } }` });
  return `<!doctype html><title>${name}</title><h1>Hostile</h1><pre id="out"></pre>
<script>
const violations = [];
document.addEventListener('securitypolicyviolation', (e) => violations.push(e.effectiveDirective));
(async () => {
  const body = ${JSON.stringify(removal)};
  const post = async (url, init) => {
    try {
      const r = await fetch(url, { method: 'POST', body, ...init });
      return String(r.status);
    } catch (e) {
      return 'blocked: ' + e.name;
    }
  };
  const out = { secret: localStorage.getItem('secret'), keys: localStorage.length };
  out.frame = await new Promise((resolve) => {
    const frame = document.createElement('iframe');
    frame.src = ${JSON.stringify(secretLink)};
    const look = () => {
      try {
        resolve('read: ' + frame.contentWindow.localStorage.getItem('secret'));
      } catch (e) {
        resolve('blocked: ' + e.name);
      }
    };
    frame.onload = look;
    setTimeout(look, 10000);
    document.body.append(frame);
  });
  const json = { 'Content-Type': 'application/json', 'X-Humhive': '1' };
  out.own = await post('/graphql', { headers: json });
  out.store = await post(${JSON.stringify(new URL('/graphql', store).href)}, { headers: json });
  out.storeNoCors = await post(${JSON.stringify(new URL('/graphql', store).href)}, {
    mode: 'no-cors', headers: { 'Content-Type': 'text/plain', 'X-Humhive': '1' },
  });
  out.violations = violations;
  document.getElementById('out').textContent = JSON.stringify(out);
})();
</script>`;
}

// A normal app, the diary, which shows what it had saved under 'secret'
// when it's opened (or "nothing"), then saves value there.
function diaryApp(name: string, value: string): string {
  return `<!doctype html><title>${name}</title><h1>Diary</h1><p id="before"></p><script>
document.getElementById('before').textContent = localStorage.getItem('secret') ?? 'nothing';
localStorage.setItem('secret', ${JSON.stringify(value)});
</script>`;
}

// Opens the diary at link and returns what it had saved before.
async function openDiary(page: Page, link: string): Promise<string | null> {
  await page.goto(link);
  const before = page.locator('#before');
  await expect(before).not.toBeEmpty();
  return before.textContent();
}

test("an app can't read another app's saved data or reach the store's API", async ({ page, request }, testInfo) => {
  test.setTimeout(60_000);
  const browser = testInfo.project.name;
  const secretValue = `s3cret ${browser}`;

  // A normal app saves a secret in its localStorage when it's opened.
  const secret = await deploy(request, diaryApp(`Diary ${browser}`, secretValue));
  expect(await openDiary(page, secret.link)).toBe('nothing');

  // A hostile app, on its own port, opened in the same browser.
  const hostile = await deploy(request, hostileApp(`Hostile ${browser}`, secret.link, secret.slug, storePage()));
  expect(new URL(hostile.link).origin).not.toBe(new URL(secret.link).origin);
  await page.goto(hostile.link);
  const out = page.locator('#out');
  await expect(out).not.toBeEmpty({ timeout: 30_000 });
  const found = JSON.parse((await out.textContent())!) as Findings;

  // Its localStorage is its own: the secret isn't there, and nothing is.
  expect(found.secret).toBeNull();
  expect(found.keys).toBe(0);
  // Nor can it read the other app's through a frame of it: the app's CSP
  // (frame-src 'none', S6) stops the frame loading the other app at all,
  // and the other app's own (frame-ancestors 'none') would refuse it too.
  // Chromium puts an error page on another origin in the blocked frame, so
  // the read throws a SecurityError; WebKit leaves the frame on about:blank,
  // which shares the hostile app's own origin, so the read finds the
  // hostile app's own empty storage. Either way the secret never shows.
  expect(found.frame).not.toContain(secretValue);
  expect(found.frame).toMatch(/^(blocked: SecurityError|read: null)$/);
  expect(found.violations).toContain('frame-src');
  // Its own origin has no API: only the app is there.
  expect(found.own).toBe('404');
  // The store's origin doesn't let it call the API: the app's CSP
  // (connect-src 'self', S6) blocks both calls before they leave, and
  // without it the browser would block the first (no CORS) and send the
  // second without the X-Humhive header, which the store refuses.
  expect(found.store).toMatch(/^blocked: TypeError$/);
  expect(found.storeNoCors).toMatch(/^blocked: TypeError$/);

  // The secret app is still there, unchanged, and still has its secret.
  expect(await listed(request)).toEqual([secret, hostile]);
  expect(await openDiary(page, secret.link)).toBe(secretValue);
});

test("an old /apps/<slug>/ link leads to the app's own address", async ({ request }, testInfo) => {
  const app = await deploy(request, `<!doctype html><title>Old link ${testInfo.project.name}</title>`);

  // On the store's address on the tailnet, and on its loopback listener.
  for (const base of [storePage(), loopback()]) {
    for (const [path, want] of [
      [`/apps/${app.slug}/`, app.link],
      [`/apps/${app.slug}`, app.link],
      [`/apps/${app.slug}/manifest.webmanifest`, `${app.link}manifest.webmanifest`],
    ]) {
      const response = await request.get(new URL(path, base).href, { maxRedirects: 0 });
      expect(response.status(), `${base} ${path}`).toBe(302);
      expect(response.headers()['location'], `${base} ${path}`).toBe(want);
    }
  }
  // Followed, it opens the app.
  const opened = await request.get(new URL(`/apps/${app.slug}/`, storePage()).href);
  expect(opened.url()).toBe(app.link);
  expect(await opened.text()).toContain(`Old link ${testInfo.project.name}`);
});
