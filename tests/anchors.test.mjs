import test from 'node:test';
import assert from 'node:assert/strict';
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';
import { isDraft, loadDraft, saveDraft } from '../src/comic/draft.ts';
import { panelAnchors, anchorSignature } from '../src/comic/anchors.ts';
import { buildPanelPrompt } from '../src/comic/panelPrompt.ts';

function sample() {
  const draft = createCampusSampleDraft();
  const scene = { id: crypto.randomUUID(), kind: 'SCENE', name: '固定银杏道', imageId: crypto.randomUUID(), description: '奶白桌在道路右侧，午后暖光' };
  const prop = { id: crypto.randomUUID(), kind: 'PROP', name: '道具 RANGE-73', imageId: crypto.randomUUID(), description: '平顶旁轴，固定棕色饰皮' };
  draft.anchors = [scene, prop];
  const panel = draft.panels[5];
  const character = draft.characters[0];
  const version = { id: crypto.randomUUID(), imageId: crypto.randomUUID(), name: character.name, appearance: character.appearance, costume: character.costume, traits: character.traits,
    frontImageId: crypto.randomUUID(), leftImageId: crypto.randomUUID(), backImageId: crypto.randomUUID(), rightImageId: crypto.randomUUID() };
  character.versions = [version]; character.activeVersionId = version.id;
  panel.referenceView = 'LEFT';
  panel.anchorReferences = [scene, prop].map(anchor => ({ anchorId: anchor.id, visibility: 'VISIBLE' }));
  return { draft, panel, scene, prop };
}

test('场景与道具跟随角色参考编号，遮挡道具不进入图片提示', () => {
  const { draft, panel, prop } = sample();
  const prompt = buildPanelPrompt(draft, panel);
  assert.match(prompt, /图1是沈知夏的左侧面/);
  assert.match(prompt, /图2是无人物的场景参考/);
  assert.match(prompt, /图3只锁定道具/);
  panel.anchorReferences[1].visibility = 'OCCLUDED';
  const hidden = buildPanelPrompt(draft, panel);
  assert.ok(!hidden.includes(prop.name) && !hidden.includes(prop.description));
  assert.equal(panelAnchors(draft, panel)[1].visibility, 'OCCLUDED');
  assert.ok(isDraft(draft));
});

test('锚定、可见状态与生成快照可保存重开，更新参考不改旧图记录', () => {
  const { draft, panel } = sample();
  const snapshots = panelAnchors(draft, panel);
  panel.generatedImage = { id: crypto.randomUUID(), source: 'ark', anchors: snapshots };
  const before = anchorSignature(snapshots);
  draft.anchors[1].description = '新的说明';
  assert.equal(anchorSignature(panel.generatedImage.anchors), before);
  const values = new Map();
  const storage = { getItem: key => values.get(key) ?? null, setItem: (key, value) => values.set(key, value) };
  assert.equal(saveDraft(storage, draft, null).status, 'saved');
  const loaded = loadDraft(storage).draft;
  assert.deepEqual(loaded.anchors, draft.anchors);
  assert.deepEqual(loaded.panels[5].anchorReferences, panel.anchorReferences);
  assert.deepEqual(loaded.panels[5].generatedImage.anchors, snapshots);
});

test('失效、重复、多场景及隐藏场景不能保存，旧稿仍有效', () => {
  const { draft, panel, scene } = sample();
  panel.anchorReferences.push({ anchorId: scene.id, visibility: 'VISIBLE' });
  assert.equal(isDraft(draft), false);
  panel.anchorReferences.pop();
  panel.anchorReferences[0].visibility = 'OCCLUDED';
  assert.equal(isDraft(draft), false);
  panel.anchorReferences[0].visibility = 'VISIBLE';
  panel.anchorReferences[0].anchorId = crypto.randomUUID();
  assert.equal(isDraft(draft), false);
  assert.ok(isDraft(createCampusSampleDraft()));
});
