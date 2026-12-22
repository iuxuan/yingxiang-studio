import test from 'node:test';
import assert from 'node:assert/strict';
import { applyReadingPreset, composeReadingPages, currentReadingPreset, groupReadingSpreads, readingPresets, stripSpacing } from '../src/comic/reading.ts';
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';
import { createSampleDraft, isDraft, saveDraft, loadDraft, STORAGE_KEY } from '../src/comic/draft.ts';

test('阅读预设独立于画风，并能通过原有草稿保存重开', () => {
  for (const preset of readingPresets) {
    const draft = createCampusSampleDraft();
    const story = structuredClone(draft.panels);
    const characters = structuredClone(draft.characters);
    applyReadingPreset(draft, preset.id);
    assert.equal(draft.stylePreset, 'ANIME_3D');
    assert.deepEqual(draft.panels, story);
    assert.deepEqual(draft.characters, characters);
    assert.equal(currentReadingPreset(draft), preset.id);
    assert.ok(isDraft(draft));
    const data = new Map();
    const storage = { getItem: key => data.get(key) ?? null, setItem: (key, value) => data.set(key, value) };
    assert.equal(saveDraft(storage, draft, null).status, 'saved');
    assert.ok(data.has(STORAGE_KEY));
    assert.equal(currentReadingPreset(loadDraft(storage).draft), preset.id);
  }
});

test('页漫保留稳定 ID 和情节顺序', () => {
  const draft = createCampusSampleDraft();
  const original = structuredClone(draft.panels);
  const pages = composeReadingPages(draft.panels);
  assert.deepEqual(pages.map(page => page.panels.length), [3, 3, 2]);
  assert.deepEqual(pages.map(page => page.layout), ['opening', 'closing', 'pair']);
  assert.deepEqual(pages.flatMap(page => page.panels.map(panel => panel.id)), draft.panels.map(panel => panel.id));
  assert.deepEqual(draft.panels, original);
  assert.ok(pages.every(page => page.panels.every(panel => panel.scene === page.panels[0].scene)));
  draft.panels.reverse();
  assert.deepEqual(composeReadingPages(draft.panels).flatMap(page => page.panels.map(panel => panel.id)), draft.panels.map(panel => panel.id));
});

test('自由场景描述变化不会把旧作品拆成八个单格页', () => {
  const { panels } = createSampleDraft();
  const pages = composeReadingPages(panels);
  assert.deepEqual(pages.map(page => page.panels.length), [3, 3, 2]);
  assert.deepEqual(pages.flatMap(page => page.panels.map(panel => panel.id)), panels.map(panel => panel.id));
});

test('奇数页双页组无重复，窄屏单页完整保留原有顺序', () => {
  const pages = composeReadingPages(createCampusSampleDraft().panels);
  const spread = groupReadingSpreads(pages, true);
  assert.deepEqual(spread.map(group => group.length), [2, 1]);
  assert.deepEqual(spread.flat().map(page => page.id), pages.map(page => page.id));
  assert.deepEqual(groupReadingSpreads(pages, false).map(group => group.length), [1, 1, 1]);
  assert.deepEqual(groupReadingSpreads([], true), []);
});

test('长对白、多条对白或多行换行单独成页，零格与单格安全处理', () => {
  const draft = createCampusSampleDraft();
  draft.panels[1].dialogues[0].text = '很长的对白'.repeat(40);
  draft.panels[4].dialogues = Array.from({ length: 4 }, (_, i) => ({
    id: crypto.randomUUID(), speakerId: null, kind: 'NARRATION', text: `第 ${i + 1} 条`,
  }));
  const pages = composeReadingPages(draft.panels);
  const longPage = pages.find(page => page.panels.includes(draft.panels[1]));
  const multiPage = pages.find(page => page.panels.includes(draft.panels[4]));
  assert.equal(longPage.panels.length, 1);
  assert.equal(longPage.layout, 'solo');
  assert.equal(multiPage.panels.length, 1);
  assert.equal(multiPage.layout, 'solo');
  assert.equal(pages.flatMap(page => page.panels).length, 8);
  assert.deepEqual(composeReadingPages([]), []);
  assert.equal(composeReadingPages([draft.panels[0]])[0].layout, 'solo');
});

test('切换三种阅读版式不改变文字位置偏好、对白顺序、图片与角色', () => {
  const draft = createCampusSampleDraft();
  draft.panels[0].letteringPlacement = 'ABOVE';
  draft.panels[1].letteringPlacement = 'OVERLAY_TOP';
  draft.panels[2].letteringPlacement = 'OVERLAY_BOTTOM';
  draft.panels[0].dialogues.push({ id: crypto.randomUUID(), speakerId: null, kind: 'SFX', text: '沙沙——' });
  const beforePanels = structuredClone(draft.panels);
  const beforeCharacters = structuredClone(draft.characters);
  for (const preset of readingPresets) {
    applyReadingPreset(draft, preset.id);
    assert.deepEqual(draft.panels, beforePanels);
    assert.deepEqual(draft.characters, beforeCharacters);
    assert.equal(draft.panels[3].letteringPlacement, 'BALLOON');
  }
});

test('条漫留白区分对白节拍、停顿特写和场景转换', () => {
  const { panels } = createCampusSampleDraft();
  assert.equal(stripSpacing(panels[1], panels[2]), 'beat');
  assert.equal(stripSpacing(panels[2], panels[3]), 'pause');
  assert.equal(stripSpacing(panels[4], panels[5]), 'pause');
  assert.equal(stripSpacing(panels[5], panels[6]), 'scene');
  assert.equal(stripSpacing(panels[7]), 'scene');
});
