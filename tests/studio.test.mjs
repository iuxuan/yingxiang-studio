import test from 'node:test';
import assert from 'node:assert/strict';
import { createStudio } from '../src/composables/useStudio.mjs';
import { generateDemo } from '../src/lib/generation.mjs';
import { loadWorkspace, saveWorkspace } from '../src/lib/storage.mjs';

function memory() { let value = null; return { getItem: () => value, setItem: (_, next) => { value = next; } }; }
const request = { prompt: '保留原来的创作', style: 'photo', ratio: '3:4', count: 2 };

test('Vue 状态层可以恢复旧版本保存的收藏和创作记录', async t => {
  const storage = memory();
  const record = await generateDemo(request, { delay: 0 });
  saveWorkspace(storage, { favorites: ['forest'], history: [record] });
  const studio = createStudio({ storage });
  t.after(studio.dispose);
  assert.deepEqual([...studio.workspace.favorites], ['forest']);
  assert.equal(studio.workspace.history[0].id, record.id);
  studio.restoreRecord(studio.workspace.history[0], true);
  assert.equal(studio.state.form.prompt, request.prompt);
  assert.equal(studio.state.result.id, record.id);
});

test('连续点击生成只创建一个任务，记录使用提交时的参数快照', async t => {
  let calls = 0;
  const studio = createStudio({ storage: memory(), generator: (...args) => { calls++; return generateDemo(args[0], { ...args[1], delay: 5 }); } });
  t.after(studio.dispose);
  Object.assign(studio.state.form, request);
  const first = studio.generate();
  const second = studio.generate();
  studio.state.form.prompt = '之后修改的描述';
  const [record] = await Promise.all([first, second]);
  assert.equal(calls, 1);
  assert.equal(studio.workspace.history.length, 1);
  assert.equal(record.prompt, request.prompt);
  assert.equal(studio.state.busy, false);
});

test('从 Vue 状态层取消预览，不会留下虚假的已完成记录', async t => {
  const studio = createStudio({ storage: memory() });
  t.after(studio.dispose);
  Object.assign(studio.state.form, request);
  const task = studio.generate();
  studio.cancelGeneration();
  await task;
  assert.equal(studio.state.busy, false);
  assert.equal(studio.workspace.history.length, 0);
  assert.equal(studio.state.result, null);
});

test('删除记录后可以撤销，撤销结果也会写回浏览器存储', async t => {
  const storage = memory();
  const record = await generateDemo(request, { delay: 0 });
  saveWorkspace(storage, { favorites: [], history: [record] });
  const studio = createStudio({ storage });
  t.after(studio.dispose);
  studio.removeRecord(record.id);
  assert.equal(studio.workspace.history.length, 0);
  studio.state.toast.action.run();
  assert.equal(studio.workspace.history.length, 1);
  assert.equal(loadWorkspace(storage).history[0].id, record.id);
});
