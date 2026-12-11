const assert = require('assert');
const fs = require('fs');

const html = fs.readFileSync('web/index.html', 'utf8');
const script = html.match(/<script>([\s\S]*)<\/script>/)[1];
new Function(script);

function fn(name) {
  const start = script.indexOf('function ' + name + '(');
  assert(start >= 0, name + ' missing');
  const next = script.indexOf('\nfunction ', start + 10);
  const nextAsync = script.indexOf('\nasync function ', start + 10);
  const ends = [next, nextAsync].filter(n => n > 0);
  return script.slice(start, Math.min(...ends));
}

const names = ['chineseWritingEligibleItems', 'chineseWritingSources', 'chineseWritingSourceDate', 'openChineseWritingForWeek', 'chineseWritingMeaningClue', 'chineseWritingWordClue', 'renderChineseWritingPrompt'];
const src = names.map(fn).join('\n');

function harness(weeks) {
  const els = {};
  const get = id => els[id] || (els[id] = { id, innerHTML: '', textContent: '', style: {}, scrollIntoView() {} });
  const body = `
    const escHTML=s=>String(s).replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
    const document={getElementById:get};
    const requestAnimationFrame=f=>f();
    const uniqueChineseItems=items=>items;
    const groupChineseWeeks=()=>weeks;
    const stopChineseWritingAudio=()=>{};
    const navigate=()=>{};
    const renderChineseWritingPicker=()=>{};
    const playChineseWritingAudio=()=>{};
    const quizResultCardHTML=()=>'';
    const loadChineseWeeks=()=>Promise.resolve();
    const pct=()=>0;
    let chineseWritingPicker={},chineseWriting={},chineseWritingAudio=null;
    ${src}
    return {chineseWritingSources,openChineseWritingForWeek,render:()=>{chineseWriting={deck:weeks[0].items,idx:0,correct:0,revealed:true,locked:false,sourceLabel:'x',audioAvailable:null};renderChineseWritingPrompt();},picker:()=>chineseWritingPicker};
  `;
  return { api: new Function('weeks', 'get', body)(weeks, get), els };
}

const item = (character, pinyin, extra) => ({ character, pinyin, meaning: '', words: null, ...extra });

// A1: pinyin only (no meaning, words null) is still dictatable.
{
  const week = { key: 'w1', label: 'L1-A', createdAt: '2026-01-01', items: [item('山', 'shān'), item('水', 'shuǐ')] };
  const { api } = harness([week]);
  const src1 = api.chineseWritingSources().find(s => s.key === 'w1');
  assert(src1, 'week with pinyin-only items must be a dictation source');
  assert.strictEqual(src1.items.length, 2);
}

// Exclusions: no pinyin, or more than one character.
{
  const week = { key: 'w2', label: 'L2', createdAt: '2026-01-01', items: [item('山', 'shān'), item('水', ''), item('人民', 'rénmín')] };
  const { api } = harness([week]);
  const s = api.chineseWritingSources().find(x => x.key === 'w2');
  assert.deepStrictEqual(s.items.map(i => i.character), ['山']);
}

// A2: no eligible items shows a visible message.
{
  const week = { key: 'w3', label: 'Empty', createdAt: '2026-01-01', items: [item('山', '')] };
  const { api, els } = harness([week]);
  api.openChineseWritingForWeek(0);
  const msg = els['zh-dictate-msg-0'];
  assert(msg && /No characters to dictate/.test(msg.textContent + msg.innerHTML), 'message must be shown on the card');
}

// A3: empty meaning/words never render as blank or null in the prompt.
{
  const week = { key: 'w4', label: 'L', createdAt: '2026-01-01', items: [item('山', 'shān')] };
  const { api, els } = harness([week]);
  api.render();
  const out = els['zh-writing-quiz'].innerHTML;
  assert(!/null|undefined/.test(out), 'no null/undefined in prompt');
  assert(!out.includes('class="zh-writing-meaning"'), 'empty meaning must be hidden');
  assert(!out.includes('Word clue'), 'empty word clue must be hidden');
}

// A3: scroll runs after the writing module is shown.
{
  const open = fn('openChineseWritingForWeek');
  assert(/requestAnimationFrame/.test(open) && open.indexOf('navigate(') < open.indexOf('scrollIntoView'), 'scroll after navigate');
}
console.log('chinese dictation checks ok');
