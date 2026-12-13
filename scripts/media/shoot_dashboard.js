// Screenshot the dashboard with puppeteer-core. See docs/images/README.md.
// usage: CHROME=/path/to/chrome node shoot_dashboard.js DASHBOARD_URL OUTDIR
const puppeteer = require('puppeteer-core');
const [url, out] = process.argv.slice(2);
(async () => {
  const b = await puppeteer.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--no-sandbox', '--hide-scrollbars', '--no-proxy-server'] });
  const p = await b.newPage();
  await p.setViewport({ width: 1360, height: 860, deviceScaleFactor: 1 });
  const shots = [
    ['dark', '', 'dashboard-dark.png', false],
    ['light', '', 'dashboard-light.png', false],
    ['dark', '#/browsers', 'browsers.png', false],
    ['dark', '#/settings', 'all-settings.png', true],
  ];
  for (const [scheme, hash, file, full] of shots) {
    await p.emulateMediaFeatures([{ name: 'prefers-color-scheme', value: scheme }]);
    await p.goto(url + hash, { waitUntil: 'load' });
    await new Promise(r => setTimeout(r, 1200));
    await p.screenshot({ path: `${out}/${file}`, fullPage: full });
    console.log('wrote', file);
  }
  await b.close();
})();
