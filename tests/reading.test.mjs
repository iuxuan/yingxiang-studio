import test from 'node:test';
import assert from 'node:assert/strict';
import { applyReadingPreset, composeReadingPages, currentReadingPreset, readingPresets, stripSpacing } from '../src/comic/reading.ts';
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';
import { isDraft, saveDraft, loadDraft, STORAGE_KEY } from '../src/comic/draft.ts';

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

test('页漫保留稳定 ID 和情节顺序，并在转场处分开', () => {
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

test('长对白单独成页，零格与单格安全处理', () => {
  const draft = createCampusSampleDraft();
  draft.panels[1].dialogues[0].text = '很长的对白'.repeat(40);
  const pages = composeReadingPages(draft.panels);
  const longPage = pages.find(page => page.panels.includes(draft.panels[1]));
  assert.equal(longPage.panels.length, 1);
  assert.equal(longPage.layout, 'solo');
  assert.equal(pages.flatMap(page => page.panels).length, 8);
  assert.deepEqual(composeReadingPages([]), []);
  assert.equal(composeReadingPages([draft.panels[0]])[0].layout, 'solo');
});

test('条漫留白区分对白节拍、停顿特写和场景转换', () => {
  const { panels } = createCampusSampleDraft();
  assert.equal(stripSpacing(panels[1], panels[2]), 'beat');
  assert.equal(stripSpacing(panels[2], panels[3]), 'pause');
  assert.equal(stripSpacing(panels[4], panels[5]), 'pause');
  assert.equal(stripSpacing(panels[5], panels[6]), 'scene');
  assert.equal(stripSpacing(panels[7]), 'scene');
});
