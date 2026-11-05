import test from 'node:test';
import assert from 'node:assert/strict';
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';
import { buildPanelPrompt } from '../src/comic/panelPrompt.ts';

test('3D 与二维韩漫画风分别进入生成提示词', () => {
  const dimensional = createCampusSampleDraft();
  const illustrated = createCampusSampleDraft('campus-club');
  assert.match(buildPanelPrompt(dimensional, dimensional.panels[5]), /3D 半写实二次元/);
  assert.doesNotMatch(buildPanelPrompt(dimensional, dimensional.panels[5]), /二维韩式彩色条漫/);
  assert.match(buildPanelPrompt(illustrated, illustrated.panels[5]), /二维韩式彩色条漫/);
});

test('同一角色版本换装时只替换本格服装描述', () => {
  const draft = createCampusSampleDraft();
  const lead = draft.characters[0];
  const panel = draft.panels[5];
  const version = { ...lead, id: crypto.randomUUID(), imageId: crypto.randomUUID(), turnaroundImageId: crypto.randomUUID() };
  lead.versions = [version];
  lead.activeVersionId = version.id;
  const before = buildPanelPrompt(draft, panel);
  const outfit = '象牙白圆领毛衣、炭灰长裤、棕色乐福鞋';
  panel.outfits = [{ characterId: lead.id, costume: outfit }];
  const after = buildPanelPrompt(draft, panel);
  assert.equal(after, before.replace(lead.costume, outfit));
  assert.match(after, /图1锁定脸/);
  assert.match(after, /图2锁定身形/);
  assert.equal(lead.activeVersionId, version.id);
});

test('单人分镜要求对话对象留在画外，双人分镜按出场角色生成', () => {
  const draft = createCampusSampleDraft();
  const panel = draft.panels[0];
  panel.characterIds = [draft.characters[0].id];
  panel.action = '沈知夏向画面左侧的来人招呼';
  assert.match(buildPanelPrompt(draft, panel), /全幅只出现这一名出场角色，对话对象在画外/);
  panel.characterIds.push(draft.characters[1].id);
  const pair = buildPanelPrompt(draft, panel);
  assert.doesNotMatch(pair, /全幅只出现这一名出场角色/);
  assert.match(pair, /林川/);
});
