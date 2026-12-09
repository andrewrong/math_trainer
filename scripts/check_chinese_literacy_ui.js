const assert = require('assert');
const fs = require('fs');

const html = fs.readFileSync('web/index.html', 'utf8');
const script = html.match(/<script>([\s\S]*)<\/script>/)[1];
new Function(script);

function fn(name) {
  const start = script.indexOf('function ' + name + '(');
  const start2 = start >= 0 ? start : script.indexOf('async function ' + name + '(');
  assert(start2 >= 0, name + ' missing');
  const from = script.lastIndexOf('function ' + name, start2 + 20);
  const next = script.indexOf('\nfunction ', from + 10);
  const nextAsync = script.indexOf('\nasync function ', from + 10);
  const ends = [next, nextAsync].filter(n => n > 0);
  return script.slice(from, Math.min(...ends));
}

// A5: the question view has the character and no pinyin/audio until reveal.
assert(script.includes('startChineseLiteracyTest'));
assert(html.includes('认读测试'));
const render = fn('renderChineseLiteracy');
assert(/s\.revealed\?`[^`]*it\.pinyin/.test(render), 'pinyin only when revealed');
assert(!/<audio|speak|Audio|new Audio/.test(render), 'no audio in the question view');
const beforeReveal = render.split('s.revealed?')[0];
assert(!beforeReveal.includes('it.pinyin'), 'pinyin used before reveal check');
assert(fn('revealChineseLiteracy').includes('revealed=true'));

// Marks post to the review evidence endpoint with the three literacy kinds.
const mark = fn('markChineseLiteracy');
assert(mark.includes("'PUT','/chinese/review'"));
assert(mark.includes("'literacy-'+state"));
for (const k of ['known', 'hesitant', 'unknown']) assert(script.includes(`['${k}'`), k);

// A6: segments of at most 20 characters.
assert(fn('startChineseLiteracyTest').includes('.slice(0,20)'));
assert(fn('startChineseLiteracyTest').includes('/review-rounds/'));

// A7: the segment result lists characters per state.
assert(render.includes('s.marks[k]') && render.includes('CHINESE_LITERACY_MARKS'));

console.log('chinese literacy ui checks ok');
