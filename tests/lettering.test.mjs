import test from 'node:test';
import assert from 'node:assert/strict';
import legacy from '../backend/internal/project/testdata/draft.json' with { type: 'json' };
import { loadDraft } from '../src/comic/draft.ts';
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';
import { imageToPage, layoutStripBalloons, layoutTemplatePages } from '../src/comic/comicLayout.ts';
import { cropTravel, moveBalloon, moveCrop, resetBalloons, useBalloons } from '../src/comic/lettering.ts';
import { baselineY, lineY } from '../src/comic/comicRender.ts';

test('首拖从自动位置起步，反向移动回原点，中心与尾尖独立限幅', () => {
  const panel = createCampusSampleDraft().panels[0];
  const image = { x: 0, y: 0, width: 760, height: 570 };
  const [b] = layoutStripBalloons(panel, image, 760);
  const delta = { x: 76, y: 57 };
  const moved = moveBalloon(undefined, b, delta, image);
  const p = imageToPage(moved, image);
  assert.ok(Math.abs(p.x - b.x - 76) < 0.04 && Math.abs(p.y - b.y - 57) < 0.04);
  assert.deepEqual(moveBalloon(moved, p, { x: -76, y: -57 }, image),
    moveBalloon(undefined, b, { x: 0, y: 0 }, image));
  const tail = moveBalloon(moved, p, { x: 3000, y: -3000 }, image, true);
  assert.deepEqual(tail, { ...moved, tailX: 1.5, tailY: -0.5 });
  assert.deepEqual(moveBalloon(tail, p, { x: -3000, y: 3000 }, image), { ...tail, x: -0.5, y: 1.5 });
  assert.equal(lineY(b, 0), baselineY(b.y - (b.lines.length - 1) * b.lineHeight / 2, b.fontSize));
  assert.equal(baselineY(100, 25), 109);
});

test('取景按实际裁切中心移动，边界反向立即生效，缩放限制为 1–4', () => {
  const draft = createCampusSampleDraft();
  draft.pageTemplates = ['FIVE_SLANT', 'THREE_CLOSE'];
  const cell = () => layoutTemplatePages(draft, 'CN_PAGE', draft.panels.map(() => ({ width: 2, height: 1 })))[0].cells[0];
  const { box, image } = cell();
  const edge = cropTravel(box, image, { x: 1e5, y: 0 });
  assert.equal(edge.x, box.x - image.x);
  assert.equal(cropTravel(box, image, { x: edge.x - 1, y: 0 }).x, edge.x - 1);
  const crop = moveCrop(box, image, 1, { x: 1e5, y: -1e5 }, 9);
  assert.equal(crop.zoom, 4);
  draft.panels[0].crop = crop;
  const actual = cell().image;
  assert.deepEqual(moveCrop(box, actual, 4, { x: 0, y: 0 }), crop);
  assert.equal(moveCrop(box, actual, 4, { x: -actual.width / 100, y: 0 }).x, +(crop.x + 0.01).toFixed(4));
  assert.equal(moveCrop(box, actual, 4, { x: 0, y: 0 }, 0).zoom, 1);
});

test('旧稿原样打开，整篇仅改文字位置，单条和整格恢复自动', () => {
  const raw = JSON.stringify(legacy);
  const { draft, status } = loadDraft({ getItem: () => raw });
  assert.equal(status, 'loaded');
  assert.equal(JSON.stringify(draft), raw);
  const panel = draft.panels[0];
  panel.dialogues = ['a', 'b'].map(id => ({ id, kind: 'SPEECH', speakerId: null, text: id, balloon: { x: 0.4, y: 0.5 } }));
  const before = structuredClone(draft);
  useBalloons(draft);
  assert.deepEqual(draft, { ...before, panels: before.panels.map(p => ({ ...p, letteringPlacement: 'BALLOON' })) });
  assert.deepEqual(resetBalloons(panel, 'a').map(d => !!d.balloon), [false, true]);
  assert.ok(resetBalloons(panel).every(d => !('balloon' in d)));
  assert.ok(panel.dialogues.every(d => d.balloon));
  assert.ok(createCampusSampleDraft().panels.every(p => p.letteringPlacement === 'BALLOON'));
});
