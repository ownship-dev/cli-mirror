// Renders the Windows icon from the brand mark. Run from the repo root, then commit ownship.ico:
//   node apps/cli/install/windows/assets/render.mjs && apps/cli/install/windows/assets/convert.sh
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '../../../../..');
const { chromium } = createRequire(join(root, 'apps/web/package.json'))('playwright');

const icon = readFileSync(join(root, 'assets/ownship-icon-light.svg'), 'utf8');
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined });
for (const px of [16, 24, 32, 48, 64, 128, 256]) {
  const page = await browser.newPage({ viewport: { width: px, height: px } });
  await page.setContent(`<style>*{margin:0}body{background:transparent}</style><div style="width:${px}px">${icon}</div>`);
  await page.screenshot({ path: join(here, `icon-${px}.png`), omitBackground: true });
}
await browser.close();
