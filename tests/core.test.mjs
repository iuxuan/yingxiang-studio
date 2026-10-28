import test from 'node:test';
import assert from 'node:assert/strict';
import { validateRequest, generateDemo } from '../dist/lib/generation.mjs';
import { loadWorkspace, saveWorkspace } from '../dist/lib/storage.mjs';
import { filterArtworks } from '../dist/lib/data.mjs';

const request = { prompt: '森林里的小屋', style: 'photo', ratio: '3:4', count: 2 };
const memory = () => { let value = null; return { getItem: () => value, setItem: (_, next) => { value = next; } }; };

test('拒绝空白描述、超长描述和无效生成参数', () => {
  for (const invalid of [{ prompt: '  ' }, { prompt: '画'.repeat(1201) }, { ratio: '0:0' }, { count: 99 }, { style: 'invalid' }]) {
    assert.throws(() => validateRequest({ ...request, ...invalid }));
  }
});
test('示例体验保留用户描述与设置，返回明确的 demo 标记和已有图片', async () => {
  const result = await generateDemo({ ...request, prompt: '  森林里的小屋  ' }, { delay: 0 });
  assert.equal(result.mode, 'demo');
  assert.equal(result.prompt, '森林里的小屋');
  assert.equal(result.ratio, '3:4');
  assert.equal(result.imageIds.length, 2);
  assert.equal(result.imageIds[0], 'forest');
});
test('取消不会返回已完成的创作，预先取消同样生效', async () => {
  const controller = new AbortController();
  const task = generateDemo(request, { signal: controller.signal, delay: 1000 });
  controller.abort();
  await assert.rejects(task, { name: 'AbortError' });
  await assert.rejects(generateDemo(request, { signal: controller.signal }), { name: 'AbortError' });
});
test('创作记录和收藏可以在重新载入时恢复', async () => {
  const storage = memory();
  const record = await generateDemo(request, { delay: 0 });
  assert.equal(saveWorkspace(storage, { favorites: ['forest'], history: [record] }), true);
  assert.deepEqual(loadWorkspace(storage), { favorites: ['forest'], history: [record] });
});
test('损坏记录和未知图片不会令页面恢复崩溃', () => {
  assert.deepEqual(loadWorkspace({ getItem: () => '{bad json' }), { favorites: [], history: [] });
  const broken = { id: '1', prompt: 'test', createdAt: new Date().toISOString(), imageIds: ['unknown'], mode: 'demo' };
  assert.deepEqual(loadWorkspace({ getItem: () => JSON.stringify({ favorites: ['forest', 'forest', 'unknown'], history: [broken] }) }), { favorites: ['forest'], history: [] });
});
test('存储被浏览器禁用时仍可进入体验，保存失败会返回可处理结果', () => {
  const disabled = { getItem() { throw new Error('denied'); }, setItem() { throw new Error('denied'); } };
  assert.deepEqual(loadWorkspace(disabled), { favorites: [], history: [] });
  assert.equal(saveWorkspace(disabled, { favorites: [], history: [] }), false);
});
test('关键词、风格、收藏条件能组合筛选作品', () => {
  assert.deepEqual(filterArtworks({ category: 'photo', query: '森林', favoriteIds: ['forest'] }).map(item => item.id), ['forest']);
  assert.equal(filterArtworks({ category: 'architecture', query: '森林' }).length, 0);
});
