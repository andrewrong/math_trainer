// covers: A4
const assert = require('assert');
const fs = require('fs');
const vm = require('vm');

const html = fs.readFileSync('web/index.html', 'utf8');
const script = html.match(/<script>([\s\S]*)<\/script>/)[1];
const message = 'This answer was not saved. You can keep going. Please tell a parent.';

function fn(name) {
  const start = script.indexOf('function ' + name + '(');
  assert(start >= 0, name + ' missing');
  const end = script.indexOf('\n}', start);
  return script.slice(start, end + 2);
}

const tag = html.match(/<main class="main-panel">\s*(<div[^>]*id="save-alert"[^>]*>)/);
assert(tag, '#save-alert must be the first child of main.main-panel');
assert(/\srole="status"/.test(tag[1]), '#save-alert must have role=status');
assert(/\shidden[\s>]/.test(tag[1]), '#save-alert must start hidden');

function harness(apiFetch) {
  const alert = { hidden: true, textContent: '' };
  const other = { style: {} };
  const context = vm.createContext({
    apiFetch,
    console: { warn() {} },
    document: { getElementById: id => (id === 'save-alert' ? alert : other) },
    setActivityShell() {},
    setSubject() {},
    showSection() {},
    renderSubjectHub() {},
  });
  vm.runInContext(['showSaveProblem', 'syncWrong', 'syncChallengeWeak', 'applyRoute'].map(fn).join('\n'), context);
  return { context, alert };
}

const q = { key: '2x3', a: 2, op: '×', b: 3, ans: 6 };
const settle = () => new Promise(resolve => setImmediate(resolve));

async function main() {
  for (const name of ['syncWrong', 'syncChallengeWeak']) {
    const failed = harness(() => Promise.reject(new Error('HTTP 500')));
    failed.context[name](q, 1);
    await settle();
    assert.strictEqual(failed.alert.hidden, false, name + ': a failed save must show the notice');
    assert.strictEqual(failed.alert.textContent, message);

    const saved = harness(() => Promise.resolve({ ok: true }));
    saved.context[name](q, 1);
    await settle();
    assert.strictEqual(saved.alert.hidden, true, name + ': a successful save must not show the notice');
  }

  const direct = harness(() => Promise.resolve({ ok: true }));
  direct.context.showSaveProblem('test:', new Error('boom'));
  assert.strictEqual(direct.alert.hidden, false, 'showSaveProblem must show the notice');
  direct.context.syncWrong(q, 1);
  await settle();
  assert.strictEqual(direct.alert.hidden, false, 'a later successful save must not hide the notice');
  direct.context.applyRoute({ subject: 'learn', page: '' });
  assert.strictEqual(direct.alert.hidden, true, 'opening another page must hide the notice');
  console.log('save alert checks ok');
}

main().catch(error => {
  console.error(error.message);
  process.exit(1);
});
