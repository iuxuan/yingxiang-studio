import test from 'node:test';
import assert from 'node:assert/strict';
import {
  addDialogue,
  createSampleDraft,
  dialogueLabel,
  isDraft,
  letteringPlacements,
  loadDraft,
  MAX_DIALOGUES_PER_PANEL,
  moveDialogue,
  movePanel,
  panelLetteringPlacement,
  removeDialogue,
  saveDraft,
  STORAGE_KEY,
  storyWarnings,
  styleOptions,
} from '../src/comic/draft.ts';
import contract from '../docs/contracts/comic-api.openapi.json' with { type: 'json' };
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';

function memory(initial = null) {
  const values = new Map(initial === null ? [] : [[STORAGE_KEY, initial]]);
  return { getItem: key => values.get(key) ?? null, setItem: (key, value) => values.set(key, value) };
}

test('旧稿可读取，采用上传图后能保存与恢复上一张', () => {
  const draft = createSampleDraft();
  const panel = draft.panels[2];
  const original = { id: crypto.randomUUID(), source: 'ark' };
  const candidate = { id: crypto.randomUUID(), source: 'upload' };
  panel.generatedImage = original;
  assert.equal(isDraft(draft), true);

  panel.generatedImage = candidate;
  panel.previousImage = original;
  const storage = memory();
  assert.equal(saveDraft(storage, draft, null).status, 'saved');
  const reopened = loadDraft(storage).draft.panels[2];
  assert.deepEqual(reopened.generatedImage, candidate);
  assert.deepEqual(reopened.previousImage, original);

  panel.previousImage = candidate;
  assert.equal(isDraft(draft), false);
  delete panel.generatedImage;
  assert.equal(isDraft(draft), false);
});

test('原型风格与阅读设置沿用已约定的 API 枚举', () => {
  const settings = contract.components.schemas.RenderSettings.properties;
  assert.deepEqual(styleOptions.map(style => style.id), settings.stylePreset.enum);
  const draft = createSampleDraft();
  assert.ok(settings.format.enum.includes(draft.format));
  draft.format = 'PAGED'; draft.direction = 'RIGHT_TO_LEFT';
  assert.ok(settings.format.enum.includes(draft.format));
  assert.ok(settings.readingDirection.enum.includes(draft.direction));
  assert.ok(isDraft(draft));
});

test('每份样例使用独立 ID，八格角色和对白关联完整', () => {
  const a = createSampleDraft(), b = createSampleDraft();
  assert.ok(isDraft(a)); assert.ok(isDraft(b));
  assert.notEqual(a.id, b.id);
  assert.notEqual(a.panels[0].id, b.panels[0].id);
  assert.deepEqual(storyWarnings(a), []);
  a.characters[0].name = '小林';
  assert.equal(b.characters[0].name, '阿青');
});

test('新草稿使用 3D 校园样例，旧作品按原内容恢复', () => {
  const storage = memory(), sample = loadDraft(storage).draft;
  assert.equal(sample.samplePreset, 'campus-club-3d');
  assert.equal(sample.stylePreset, 'ANIME_3D');
  assert.equal(sample.format, 'VERTICAL_STRIP');
  assert.deepEqual(storyWarnings(sample), []);
  assert.equal(saveDraft(storage, sample, null).status, 'saved');
  assert.equal(loadDraft(storage).draft.samplePreset, 'campus-club-3d');

  const previousCampus = createCampusSampleDraft('campus-club');
  assert.deepEqual(loadDraft(memory(JSON.stringify(previousCampus))).draft, previousCampus);

  const previous = createSampleDraft();
  assert.deepEqual(loadDraft(memory(JSON.stringify(previous))).draft, previous);
});

test('编辑、重排、保存与重开保留所有字段和稳定 ID', () => {
  const storage = memory(), draft = createSampleDraft();
  const panel = draft.panels[0], originalId = panel.id;
  panel.action = '主角把雨伞放在门边'; panel.dialogues[0].text = '雨终于停了。';
  draft.characters[0].name = '小林'; draft.storyBrief = '雨天回家的一次惊喜。';
  draft.format = 'PAGED'; draft.direction = 'RIGHT_TO_LEFT'; draft.stylePreset = 'JP_MONO_TONE';
  assert.equal(movePanel(draft, originalId, 1), true);
  const saved = saveDraft(storage, draft, null);
  assert.equal(saved.status, 'saved');
  const restored = loadDraft(storage);
  assert.equal(restored.status, 'loaded'); assert.deepEqual(restored.draft, saved.draft);
  assert.equal(restored.draft.panels[1].id, originalId);
  assert.equal(restored.draft.panels[1].dialogues[0].text, '雨终于停了。');
  assert.equal(restored.draft.characters[0].name, '小林');
});

test('越界或不存在的分镜移动不改动草稿', () => {
  const draft = createSampleDraft(), before = structuredClone(draft);
  assert.equal(movePanel(draft, draft.panels[0].id, -1), false);
  assert.equal(movePanel(draft, draft.panels[7].id, 1), false);
  assert.equal(movePanel(draft, 'missing', 1), false);
  assert.deepEqual(draft, before);
});

test('损坏与未来版本记录不被读取过程覆盖', () => {
  for (const raw of ['{broken', JSON.stringify({ schemaVersion: 99 }), 'x'.repeat(150001)]) {
    const storage = memory(raw), loaded = loadDraft(storage);
    assert.equal(loaded.status, 'invalid'); assert.equal(loaded.raw, raw);
    assert.equal(storage.getItem(STORAGE_KEY), raw); assert.ok(isDraft(loaded.draft));
  }
});

test('配额不足和禁用存储返回失败，当前草稿保持可编辑', () => {
  const draft = createSampleDraft(), before = structuredClone(draft);
  const storage = { getItem: () => null, setItem: () => { throw new Error('QuotaExceeded'); } };
  assert.equal(saveDraft(storage, draft, null).status, 'unavailable');
  assert.equal(loadDraft(null).status, 'unavailable');
  assert.deepEqual(draft, before);
});

test('旧页面不能覆盖另一个页面已经保存的草稿', () => {
  const storage = memory(), a = loadDraft(storage), b = loadDraft(storage);
  a.draft.title = '页面一的作品'; b.draft.title = '页面二的作品';
  assert.equal(saveDraft(storage, a.draft, a.raw).status, 'saved');
  assert.equal(saveDraft(storage, b.draft, b.raw).status, 'conflict');
  assert.equal(loadDraft(storage).draft.title, '页面一的作品');
});

test('损坏角色引用、重复 ID 和不支持的版式不能保存', () => {
  const mutations = [d => { d.panels[0].characterIds = ['unknown']; },
    d => { d.panels[0].id = d.panels[1].id; }, d => { d.direction = 'RIGHT_TO_LEFT'; },
    d => { d.panels[0].dialogues[0].speakerId = d.characters[1].id; },
    d => { d.stylePreset = 'UNSUPPORTED'; }, d => { d.panels[0].action = 123; }];
  for (const mutate of mutations) {
    const storage = memory(), draft = createSampleDraft(); mutate(draft);
    assert.equal(saveDraft(storage, draft, null).status, 'invalid'); assert.equal(storage.getItem(STORAGE_KEY), null);
  }
});

test('对白纯文字保存，长对白和空字段产生审阅提醒', () => {
  const storage = memory(), draft = createSampleDraft();
  draft.panels[0].dialogues[0].text = '<img src=x onerror=alert(1)>';
  const saved = saveDraft(storage, draft, null);
  assert.equal(saved.status, 'saved');
  assert.equal(loadDraft(storage).draft.panels[0].dialogues[0].text, '<img src=x onerror=alert(1)>');
  draft.title = ''; draft.panels[1].action = ''; draft.panels[1].dialogues[0].text = '字'.repeat(81);
  assert.equal(storyWarnings(draft).length, 3);
});

test('工作台新增角色资料可保存恢复，旧草稿无需这些可选字段', () => {
  const storage = memory(), draft = createSampleDraft();
  assert.ok(isDraft(draft));
  draft.characters[0].details = { age: '26', gender: '男', occupation: '漫画编辑', summary: '在日常中寻找故事', backstory: '加班后回家，与猫相互陪伴。', notes: '眼镜与衣服保持一致' };
  assert.equal(saveDraft(storage, draft, null).status, 'saved');
  assert.deepEqual(loadDraft(storage).draft.characters[0].details, draft.characters[0].details);
  delete draft.characters[0].details;
  assert.ok(isDraft(draft));
});

test('非法或超长的角色详细资料不能覆盖已保存草稿', () => {
  for (const details of [null, {}, { age: 26, gender: '男', occupation: '', summary: '', backstory: '', notes: '' },
    { age: '26', gender: '男', occupation: '', summary: '长'.repeat(121), backstory: '', notes: '' }]) {
    const storage = memory(), draft = createSampleDraft(); draft.characters[0].details = details;
    assert.equal(saveDraft(storage, draft, null).status, 'invalid');
    assert.equal(storage.getItem(STORAGE_KEY), null);
  }
});

test('对白增删排序保持稳定 ID、8 条上限且不改分镜顺序，音效不显示为旁白', () => {
  const draft = createSampleDraft();
  const panel = draft.panels[0];
  const panelOrderBefore = draft.panels.map(p => p.id);
  panel.dialogues = [];
  assert.equal(isDraft(draft), true);

  const first = addDialogue(panel, { kind: 'SFX', text: '哗啦——' });
  const second = addDialogue(panel, { kind: 'SPEECH', speakerId: panel.characterIds[0], text: '第一句\n换行' });
  const third = addDialogue(panel, { kind: 'NARRATION', text: '   ' });
  assert.ok(first && second && third);
  assert.equal(new Set([first.id, second.id, third.id]).size, 3);
  assert.equal(first.speakerId, null);
  assert.equal(dialogueLabel(first, draft.characters), '音效');
  assert.equal(dialogueLabel(third, draft.characters), '旁白');
  assert.equal(dialogueLabel(second, draft.characters), draft.characters[0].name);

  assert.equal(moveDialogue(panel, first.id, -1), false);
  assert.equal(moveDialogue(panel, third.id, 1), false);
  assert.equal(moveDialogue(panel, second.id, -1), true);
  assert.deepEqual(panel.dialogues.map(d => d.id), [second.id, first.id, third.id]);
  assert.deepEqual(draft.panels.map(p => p.id), panelOrderBefore);

  assert.equal(removeDialogue(panel, third.id), true);
  assert.equal(removeDialogue(panel, 'missing'), false);
  assert.deepEqual(panel.dialogues.map(d => d.id), [second.id, first.id]);

  while (panel.dialogues.length < MAX_DIALOGUES_PER_PANEL) {
    assert.ok(addDialogue(panel, { kind: 'NARRATION', text: '补位' }));
  }
  assert.equal(addDialogue(panel), null);
  assert.equal(panel.dialogues.length, 8);
  assert.equal(isDraft(draft), true);
});

test('letteringPlacement 支持缺省旧稿、四种枚举持久化并拒绝非法值与 THOUGHT', () => {
  const draft = createSampleDraft();
  assert.equal(draft.panels[0].letteringPlacement, undefined);
  assert.equal(panelLetteringPlacement(draft.panels[0]), 'BELOW');
  assert.equal('letteringPlacement' in draft.panels[0], false);

  letteringPlacements.forEach((option, index) => {
    draft.panels[index + 1].letteringPlacement = option.id;
  });
  draft.panels[1].dialogues = [
    { id: crypto.randomUUID(), speakerId: null, kind: 'NARRATION', text: '雨'.repeat(500) },
    { id: crypto.randomUUID(), speakerId: null, kind: 'SFX', text: 'ContinuousEnglishStringWithoutSpaces1234567890' },
  ];
  const storage = memory();
  const saved = saveDraft(storage, draft, null);
  assert.equal(saved.status, 'saved');
  const reopened = loadDraft(storage).draft;
  assert.equal(reopened.panels[0].letteringPlacement, undefined);
  assert.equal('letteringPlacement' in reopened.panels[0], false);
  letteringPlacements.forEach((option, index) => {
    assert.equal(reopened.panels[index + 1].letteringPlacement, option.id);
  });
  assert.equal(reopened.panels[1].dialogues[0].text.length, 500);

  for (const bad of ['', null, 'CENTER', 'below', 123]) {
    const broken = createSampleDraft();
    broken.panels[0].letteringPlacement = bad;
    assert.equal(isDraft(broken), false);
    assert.equal(saveDraft(memory(), broken, null).status, 'invalid');
  }

  const thoughtDraft = createSampleDraft();
  thoughtDraft.panels[0].dialogues[0].kind = 'THOUGHT';
  assert.equal(isDraft(thoughtDraft), false);
});
