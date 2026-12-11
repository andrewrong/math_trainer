const assert = require('assert');
const fs = require('fs');

const html = fs.readFileSync('web/index.html', 'utf8');
const script = html.match(/<script>([\s\S]*)<\/script>/)[1];
new Function(script);

function fn(name) {
  const start = script.indexOf('function ' + name + '(');
  assert(start >= 0, name + ' missing');
  let from = script.lastIndexOf('function ' + name, start + 20);
  if (script.slice(from - 6, from) === 'async ') from -= 6;
  const next = script.indexOf('\nfunction ', from + 10);
  const nextAsync = script.indexOf('\nasync function ', from + 10);
  const ends = [next, nextAsync].filter(n => n > 0);
  return script.slice(from, Math.min(...ends));
}

const names = ['chineseMarkButtons', 'chineseTodayMarks', 'initChineseToday', 'renderChineseToday', 'revealChineseToday', 'markChineseToday'];
const src = names.map(fn).join('\n');

const marksSrc = script.match(/const CHINESE_LITERACY_MARKS=(\[\[.*\]\]);/)[1];

function harness(responses) {
  const calls = [];
  const page = { innerHTML: '' };
  const body = `
    let chineseToday=null;
    const document={getElementById:id=>id==='chinese-today-page'?page:null};
    const escHTML=s=>String(s).replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
    const navigate=()=>{};
    const apiFetch=async(method,path,body)=>{calls.push({method,path,body});const r=responses.shift();if(r instanceof Error)throw r;return r;};
    const CHINESE_LITERACY_MARKS=${marksSrc};
    ${src}
    return {initChineseToday,revealChineseToday,markChineseToday};`;
  const api = new Function('calls', 'page', 'responses', body)(calls, page, responses);
  return { api, calls, page };
}

const items = [
  { character: '山', pinyin: 'shān', meaning: 'mountain' },
  { character: '水', pinyin: 'shuǐ', meaning: 'water' },
];

(async () => {
  // Route and entry points.
  assert(script.includes("route.page==='today'"), 'route chinese/today');
  assert(html.includes('id="chinese-today-page"'));
  assert(html.includes("navigate('#/chinese/today')"), 'entry point');
  assert(script.includes("today-review-card") || html.includes('Review Chinese words'));

  // covers: A1
  // A1: queue requested, one big character and progress.
  {
    const { api, calls, page } = harness([{ items }]);
    await api.initChineseToday();
    assert.deepStrictEqual(calls[0], { method: 'GET', path: '/chinese/review/queue', body: undefined });
    assert(page.innerHTML.includes('山'));
    assert(!page.innerHTML.includes('水'));
    assert(page.innerHTML.includes('1 / 2'));
    assert(/260px/.test(page.innerHTML) || /260px/.test(html), 'big character');

    // covers: A2
    // A2: no pinyin or meaning before reveal.
    assert(!page.innerHTML.includes('shān'));
    assert(!page.innerHTML.includes('mountain'));
    assert(!/<audio|autoplay/.test(page.innerHTML));
    api.revealChineseToday();
    assert(page.innerHTML.includes('shān'));
    assert(page.innerHTML.includes('mountain'));
  }

  // covers: A3
  // A3: each mark is sent with its literacy kind, then the next character shows.
  for (const [state, label] of [['unknown', 'Not yet'], ['hesitant', 'Not sure'], ['known', 'I know it']]) {
    const { api, calls, page } = harness([{ items }, {}]);
    await api.initChineseToday();
    assert(page.innerHTML.includes(label), label);
    await api.markChineseToday(state);
    const put = calls[1];
    assert.strictEqual(put.method, 'PUT');
    assert.strictEqual(put.path, '/chinese/review');
    assert.strictEqual(put.body.kind, 'literacy-' + state);
    assert.strictEqual(put.body.character, '山');
    assert(page.innerHTML.includes('水'));
    assert(page.innerHTML.includes('2 / 2'));
    assert(!page.innerHTML.includes('shuǐ'));
  }

  // Finished screen after the last item.
  {
    const { api, page } = harness([{ items: [items[0]] }, {}]);
    await api.initChineseToday();
    await api.markChineseToday('known');
    assert(page.innerHTML.includes("navigate('#/home')"));
  }

  // covers: A4
  // A4: empty queue and failed load.
  {
    const { api, page } = harness([{ items: [] }]);
    await api.initChineseToday();
    assert(page.innerHTML.includes('Nothing to review today'));
  }
  {
    const { api, page } = harness([new Error('boom')]);
    await api.initChineseToday();
    assert(/Retry/.test(page.innerHTML));
    assert(page.innerHTML.includes('initChineseToday()'));
  }

  console.log('chinese today ui checks ok');
})().catch(e => { console.error(e); process.exit(1); });
