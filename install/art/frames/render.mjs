// Renders the installer window's artwork at 2x; the setup draws its text over it. Run from the
// repo root and commit the PNGs: node apps/cli/install/art/frames/render.mjs
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '../../../../..');
const { chromium } = createRequire(join(root, 'apps/web/package.json'))('playwright');
const mark = readFileSync(join(root, 'assets/ownship-icon-light.svg'), 'utf8');

// The window is 420x280; keep in step with art.W/art.H and the layouts drawing over it.
const W = 420, H = 280, CX = 210, CY = 96, FRAMES = 30;

function scene(t, state) {
  const pulse = 0.5 + 0.5 * Math.sin(t * Math.PI * 2);
  const angle = t * 360;
  const glow = state === 'busy' ? 0.35 + 0.25 * pulse : state === 'error' ? 0.25 : 0.45;
  const glowColor = state === 'error' ? '248,113,113' : '91,91,255';
  const ring = state === 'busy'
    ? `<svg width="${W}" height="${H}" style="position:absolute;inset:0">
         <circle cx="${CX}" cy="${CY}" r="50" fill="none" stroke="rgba(255,255,255,.06)" stroke-width="2"/>
         <circle cx="${CX}" cy="${CY}" r="50" fill="none" stroke="url(#g)" stroke-width="2.5" stroke-linecap="round"
                 stroke-dasharray="80 235" transform="rotate(${angle} ${CX} ${CY})"/>
         <defs><linearGradient id="g"><stop offset="0" stop-color="#5b5bff" stop-opacity="0"/><stop offset="1" stop-color="#8f8fff"/></linearGradient></defs>
       </svg>`
    : '';
  const badge = state === 'busy' ? '' : state === 'done'
    ? `<div style="position:absolute;left:${CX + 14}px;top:${CY + 14}px;width:26px;height:26px;border-radius:50%;background:#34d399;border:3px solid #0a0a0a;display:grid;place-items:center">
         <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="#0a0a0a" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg></div>`
    : `<div style="position:absolute;left:${CX + 14}px;top:${CY + 14}px;width:26px;height:26px;border-radius:50%;background:#f87171;border:3px solid #0a0a0a;display:grid;place-items:center;color:#0a0a0a;font:800 15px Inter,sans-serif">!</div>`;
  // An indeterminate bar: a highlight sweeping across a faint track.
  const barW = 220, barX = CX - barW / 2, seg = 70;
  const pos = -seg + (barW + seg) * ((t * 1.0) % 1);
  const bar = state === 'busy'
    ? `<div style="position:absolute;left:${barX}px;top:246px;width:${barW}px;height:3px;border-radius:2px;background:rgba(255,255,255,.07);overflow:hidden">
         <div style="position:absolute;left:${pos}px;width:${seg}px;height:3px;border-radius:2px;background:linear-gradient(90deg,transparent,#8f8fff,transparent)"></div></div>`
    : '';
  return `<div style="position:absolute;inset:0;background:#0a0a0a"></div>
    <div style="position:absolute;inset:0;background-image:linear-gradient(rgba(255,255,255,.035) 1px,transparent 1px),linear-gradient(90deg,rgba(255,255,255,.035) 1px,transparent 1px);background-size:20px 20px;mask-image:radial-gradient(ellipse at 50% 35%,#000 0%,transparent 70%)"></div>
    <div style="position:absolute;left:${CX - 90}px;top:${CY - 90}px;width:180px;height:180px;border-radius:50%;background:radial-gradient(circle,rgba(${glowColor},${glow}) 0%,transparent 65%)"></div>
    ${ring}
    <div style="position:absolute;left:${CX - 28}px;top:${CY - 28}px;width:56px;filter:drop-shadow(0 0 18px rgba(${glowColor},.7))">${mark}</div>
    ${badge}${bar}
    <div style="position:absolute;inset:0;border:1px solid rgba(255,255,255,.08);border-radius:0"></div>`;
}

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined });
const page = await browser.newPage({ viewport: { width: W, height: H }, deviceScaleFactor: 2 });
const shot = async (name, html) => {
  await page.setContent(`<style>*{margin:0}body{width:${W}px;height:${H}px;overflow:hidden;position:relative}svg{display:block}</style>${html}`);
  await page.screenshot({ path: join(here, `${name}.png`) });
};
for (let i = 0; i < FRAMES; i++) await shot(`busy-${String(i).padStart(2, '0')}`, scene(i / FRAMES, 'busy'));
await shot('done', scene(0, 'done'));
await shot('error', scene(0, 'error'));
await browser.close();
