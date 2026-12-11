// covers: A1 A2 A3 A4 A5
const assert = require('assert');
const fs = require('fs');

const html = fs.readFileSync('web/index.html', 'utf8');
const shell = fs.readFileSync('web/static/app-shell.css', 'utf8');
assert(fs.existsSync('web/static/theme.css'), 'web/static/theme.css missing');
const theme = fs.readFileSync('web/static/theme.css', 'utf8');

// Tokens on :root
const root = (theme.match(/:root\s*\{([^}]*)\}/) || [])[1] || '';
const vars = {};
for (const m of root.matchAll(/--([\w-]+)\s*:\s*(#[0-9a-fA-F]{6})\s*;/g)) vars[m[1]] = m[2].toUpperCase();
const expected = {
  bg: '#F3EEE2', card: '#FBF7EE', ink: '#2E2A24', 'ink-sub': '#5C5547', line: '#DDD3BF',
  accent: '#3F6B52', 'on-accent': '#FFFFFF', 'accent-soft': '#E3EBDD', warn: '#80520F', 'warn-bg': '#F5E7CB',
};
for (const [k, v] of Object.entries(expected)) assert.strictEqual(vars[k], v, `token --${k}`);

// theme.css linked after the inline styles
const styleEnd = html.lastIndexOf('</style>', html.indexOf('</head>'));
const linkAt = html.indexOf('/static/theme.css');
assert(linkAt > styleEnd && styleEnd > 0, 'theme.css must be linked after inline styles');

// WCAG contrast
function lum(hex) {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((v) => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
}
function contrast(a, b) {
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}
const pairs = [
  ['ink', 'bg'], ['ink', 'card'], ['ink-sub', 'bg'], ['ink-sub', 'card'],
  ['warn', 'warn-bg'], ['warn', 'card'], ['on-accent', 'accent'], ['accent', 'card'], ['accent', 'accent-soft'],
];
for (const [fg, bg] of pairs) {
  const r = contrast(vars[fg], vars[bg]);
  assert(r >= 4.5, `contrast ${fg} on ${bg} = ${r.toFixed(2)}`);
}

// Old theme gone
assert(!/#d6eaf8|#185fa5/i.test(html + shell + theme), 'old blue theme remains');

// Typography and touch
assert(/font-size:\s*18px/.test(theme), 'base font-size 18px');
assert(theme.includes("'PingFang SC'") && theme.includes("'Noto Sans SC'"), 'font stack');
assert(/Kaiti SC/.test(theme) && /STKaiti/.test(theme), 'kai font');
assert(/min-height:\s*56px/.test(theme), '56px touch targets');
assert(/border-radius:\s*24px/.test(theme), '24px card radius');

// Rail
for (const id of ['nav-today', 'nav-learn', 'nav-reading']) assert(html.includes(`id="${id}"`), id);
assert(/@media\s*\(min-width:\s*900px\)/.test(theme), 'rail media query');
assert(/width:\s*132px/.test(theme), 'rail 132px');
for (const zh of ['今天', '学科', '阅读']) assert(html.includes(zh), zh);
assert(/\.subj\.on\{[^}]*var\(--accent\)/.test(theme.replace(/\s+/g, '')), 'current item filled with accent');

// Parent entry: press and hold
const parent = html.match(/<button[^>]*id="nav-parent"[^>]*>/)[0];
assert(!/onclick=/.test(parent), 'parent entry must not navigate on click');
assert(parent.includes('Parent') || /id="nav-parent"[\s\S]{0,300}Parent/.test(html));
assert(html.includes('Press and hold'), 'hint text');
assert(/function\s+startParentHold/.test(html) && /1000/.test(html.match(/function\s+startParentHold[\s\S]*?\n\}/)[0]), '1s hold');
for (const ev of ['touchstart', 'mousedown', 'touchend', 'mouseup']) assert(html.includes(ev), ev);

// Today / Subjects
for (const name of ['Math', 'English', 'Chinese', 'Piano']) assert(html.includes(`<h2>${name}</h2>`), name);
assert(/\.subject-grid\{[^}]*repeat\(2/.test(shell.replace(/\s+/g, '')), '2x2 grid');
assert(/\.today-step\{[^}]*border-radius:24px/.test(theme.replace(/\s+/g, '')) || /today-step[^{]*\{[^}]*24px/.test(theme), 'today cards');
console.log('check_theme_ui ok');
