import test from 'node:test';
import assert from 'node:assert/strict';
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';
import { bodyReferenceImage, buildPanelPrompt, panelReferences, referenceViewFor } from '../src/comic/panelPrompt.ts';
import { isDraft, referenceViews } from '../src/comic/draft.ts';

test('四种画风预设各自注入独立渲染指令且互不串台', () => {
  const dimensional = createCampusSampleDraft();
  const illustrated = createCampusSampleDraft('campus-club');
  const cnClearline = { ...createCampusSampleDraft('campus-club'), stylePreset: 'CN_COLOR_CLEARLINE' };
  const jpMono = { ...createCampusSampleDraft('campus-club'), stylePreset: 'JP_MONO_TONE' };

  const p3d = buildPanelPrompt(dimensional, dimensional.panels[5]);
  const pKr = buildPanelPrompt(illustrated, illustrated.panels[5]);
  const pCn = buildPanelPrompt(cnClearline, cnClearline.panels[5]);
  const pJp = buildPanelPrompt(jpMono, jpMono.panels[5]);

  assert.match(p3d, /3D 半写实二次元/);
  assert.doesNotMatch(p3d, /二维韩式彩色条漫|二维国漫清线彩页|传统日漫黑白页漫/);

  assert.match(pKr, /二维韩式彩色条漫/);
  assert.doesNotMatch(pKr, /二维国漫清线彩页|传统日漫黑白页漫/);

  assert.match(pCn, /二维国漫清线彩页/);
  assert.match(pCn, /赛璐珞平涂/);
  assert.doesNotMatch(pCn, /严禁出现任何彩色|二维韩式彩色条漫/);

  assert.match(pJp, /传统日漫黑白页漫/);
  assert.match(pJp, /纯黑白墨线与印刷网点纸质感/);
  assert.match(pJp, /严禁出现任何彩色/);
  assert.doesNotMatch(pJp, /赛璐珞平涂|二维韩式彩色条漫/);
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

test('镜头左右位置不当作侧面，明确视角和手工选择才切换参考', () => {
  const cases = [
    ['平视广角，人物在画面左侧', 'FRONT'], ['同侧平视，学姐在右', 'FRONT'],
    ['严格左侧面胸上近景', 'LEFT'], ['知夏右侧近景，向画面左侧看', 'RIGHT'],
    ['从正后方平视的全身远景', 'BACK'], ['两人身后的跟拍', 'BACK'],
  ];
  for (const [angle, expected] of cases) assert.equal(referenceViewFor({ angle }), expected);
  assert.equal(referenceViewFor({ angle: '正后方', referenceView: 'LEFT' }), 'LEFT');
});

test('单视角参考选择、提示词编号和生成记录一致，换装保留身份图', () => {
  const draft = createCampusSampleDraft();
  const character = draft.characters[0];
  const version = { id: crypto.randomUUID(), imageId: crypto.randomUUID(), turnaroundImageId: crypto.randomUUID(),
    name: character.name, appearance: character.appearance, costume: character.costume, traits: character.traits };
  for (const view of referenceViews) version[view.field] = crypto.randomUUID();
  character.versions = [version];
  character.activeVersionId = version.id;
  const panel = draft.panels[5];
  for (const view of referenceViews) {
    panel.referenceView = view.id;
    assert.equal(bodyReferenceImage(version, panel), version[view.field]);
    assert.deepEqual(panelReferences(draft, panel), [{ characterId: character.id, versionId: version.id, view: view.id, ...(view.id !== 'FRONT' ? { singleView: true } : {}) }]);
    const before = buildPanelPrompt(draft, panel);
    if (view.id === 'FRONT') {
      assert.ok(before.includes('图2是同一人的正面单人参考'));
      assert.match(before, /两张图是同一人/);
    } else {
      assert.ok(before.includes('图1是沈知夏的' + view.name + '单人参考'));
      assert.ok(!before.includes('图2'), 'side/back input must not include the competing frontal portrait');
    }
    panel.outfits = [{ characterId: character.id, costume: '象牙白针织衫与炭灰长裤' }];
    assert.equal(bodyReferenceImage(version, panel), version[view.field]);
    assert.match(buildPanelPrompt(draft, panel), /象牙白针织衫与炭灰长裤/);
    delete panel.outfits;
  }
  assert.ok(isDraft(draft));
  delete version.rightImageId;
  assert.equal(isDraft(draft), false, 'partial view sets must not silently use the full sheet');
});

test('对白保留在文字层，生成提示词不含真实对白', () => {
  const draft = createCampusSampleDraft();
  const panel = draft.panels[5];
  panel.dialogues[0].text = '仅在阅读器出现的对白：ABCD测试';
  const prompt = buildPanelPrompt(draft, panel);
  assert.match(prompt, /所有对白由外部文字层添加/);
  assert.ok(!prompt.includes(panel.dialogues[0].text));
});
