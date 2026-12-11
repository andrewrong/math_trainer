const fs = require('fs');

const file = 'web/index.html';
const html = fs.readFileSync(file, 'utf8');
const VOID = new Set(['area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'param', 'source', 'track', 'wbr']);

const bodyStart = html.search(/<body[\s>]/i);
const start = bodyStart < 0 ? 0 : bodyStart;
const lineAt = (pos) => html.slice(0, pos).split('\n').length;
const errors = [];
const fail = (pos, msg) => errors.push(`${file}:${lineAt(pos)}: ${msg}: ${html.split('\n')[lineAt(pos) - 1].trim().slice(0, 100)}`);

const stack = [];
const tagRe = /<!--[\s\S]*?-->|<(\/?)([a-zA-Z][a-zA-Z0-9-]*)((?:"[^"]*"|'[^']*'|[^'">])*)>/g;
tagRe.lastIndex = start;
let m;
while ((m = tagRe.exec(html))) {
  if (m[0].startsWith('<!--')) continue;
  const closing = m[1] === '/';
  const name = m[2].toLowerCase();
  const attrs = m[3];
  if (closing && name === 'html') continue;
  if (closing) {
    const top = stack[stack.length - 1];
    if (!top || top.name !== name) {
      fail(m.index, `closing </${name}> does not match open <${top ? top.name : 'nothing'}>`);
      const i = stack.map((e) => e.name).lastIndexOf(name);
      if (i >= 0) stack.length = i;
    } else {
      stack.pop();
    }
    continue;
  }
  if (name === 'script' || name === 'style') {
    const end = html.toLowerCase().indexOf('</' + name, tagRe.lastIndex);
    if (end < 0) { fail(m.index, `unterminated <${name}>`); break; }
    tagRe.lastIndex = html.indexOf('>', end) + 1;
    continue;
  }
  const cls = (/class\s*=\s*(?:"([^"]*)"|'([^']*)')/.exec(attrs) || [])[1] || (/class\s*=\s*'([^']*)'/.exec(attrs) || [])[1] || '';
  const classes = cls.split(/\s+/);
  if (classes.includes('sec') && !stack.some((e) => e.name === 'main' && e.classes.includes('main-panel'))) {
    fail(m.index, 'sec element outside main.main-panel');
  }
  if (VOID.has(name) || attrs.trimEnd().endsWith('/')) continue;
  stack.push({ name, classes, pos: m.index });
}
for (const e of stack) {
  if (e.name !== 'body' && e.name !== 'html') fail(e.pos, `<${e.name}> is never closed`);
}

if (errors.length) {
  console.error(errors.join('\n'));
  process.exit(1);
}
console.log('layout ok');
