// covers: A5
const assert = require('assert');
const fs = require('fs');
const vm = require('vm');

const html = fs.readFileSync('web/index.html', 'utf8');

// Source of a top-level declaration in the page: one line, or up to the closing brace.
function source(name) {
  const match = html.match(new RegExp(`^(async )?function ${name}\\(.*$`, 'm'));
  assert(match, `the page needs ${name}()`);
  if (match[0].endsWith('}')) return match[0];
  return html.slice(match.index, html.indexOf('\n}', match.index) + 2);
}

const zoneLine = html.match(/^const LEARNING_TIME_ZONE=.*$/m);
assert(zoneLine, 'the page needs LEARNING_TIME_ZONE');
assert(zoneLine.index < html.indexOf('let todayPlan=loadTodayPlan()'),
  'LEARNING_TIME_ZONE must be declared before loadTodayPlan() runs');

const code = [zoneLine[0], ...['learningDateKey', 'shiftDateKey', 'weekStartKey', 'todayKey',
  'dailyStreak', 'renderWeeklyProgress', 'renderHistory'].map(source)].join('\n');

// Runs the page code as if it were the moment `now`.
function page(now, globals) {
  const fixed = Date.parse(now);
  class FixedDate extends Date {
    constructor(...args) { if (args.length) super(...args); else super(fixed); }
    static now() { return fixed; }
  }
  const context = vm.createContext({ Date: FixedDate, Intl, ...globals });
  vm.runInContext(code, context);
  return context;
}

async function check(zone) {
  process.env.TZ = zone;

  // Beijing 2026-12-25 07:30.
  assert.strictEqual(page('2026-12-24T23:30:00Z').todayKey(), '2026-12-25', `${zone}: today`);

  // Beijing Monday 2026-12-28 07:30.
  const monday = page('2026-12-27T23:30:00Z');
  assert.strictEqual(monday.weekStartKey(monday.todayKey()), '2026-12-28', `${zone}: week start`);

  // Practice on Beijing 24 and 25 December, seen at 00:30 on the 25th.
  const done = { '2026-12-24': {}, '2026-12-25': {} };
  const daily = page('2026-12-24T16:30:00Z', { dailyDoneMap: () => done });
  assert.strictEqual(daily.dailyStreak(), 2, `${zone}: daily streak`);

  // Records at Beijing 24 December 23:50 and 25 December 00:10.
  const records = [{ date: '2026-12-24T15:50:00.000Z', area: 'add' }, { date: '2026-12-24T16:10:00.000Z', area: 'add' }];
  const nodes = {};
  const history = page('2026-12-24T16:30:00Z', {
    loadHistory: async () => records,
    histFilter: 'none',
    drawChart: () => {},
    document: { getElementById: id => (nodes[id] = nodes[id] || {}) },
  });
  await history.renderHistory();
  assert.strictEqual(nodes['streak-num'].textContent, 2, `${zone}: history streak`);

  // Beijing Monday 07:30: that morning's record counts, the Sunday before does not.
  const week = page('2026-12-27T23:30:00Z', { todayPlan: { completedFull: [] }, todayCheckIcon: () => '' });
  const progress = week.renderWeeklyProgress([{ date: '2026-12-27T23:00:00.000Z' }, { date: '2026-12-27T15:00:00.000Z' }]);
  assert(progress.includes('1 of 5 sessions'), `${zone}: weekly progress`);
  assert(progress.includes('<div class="week-day done"><span>Mon</span>'), `${zone}: Monday done`);
}

(async () => {
  for (const zone of ['UTC', 'Asia/Shanghai', 'America/Los_Angeles']) await check(zone);

  const cut = 'toISOString().slice(0,10)';
  assert.strictEqual(html.split(cut).length, 2, `only shiftDateKey may use ${cut}`);
  assert(source('shiftDateKey').includes(cut), `only shiftDateKey may use ${cut}`);
  console.log('Learning day checks ok');
})().catch(error => { console.error(error.message); process.exit(1); });
