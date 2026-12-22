import test from 'node:test';
import assert from 'node:assert/strict';
import legacy from '../backend/internal/project/testdata/draft.json' with { type: 'json' };
import fields from '../backend/internal/project/testdata/lettering.json' with { type: 'json' };
import { isDraft, letteringPlacements, panelLetteringPlacement } from '../src/comic/draft.ts';
import { composeReadingPages } from '../src/comic/reading.ts';
import { pageTemplates, templatePolygons } from '../src/comic/pageTemplates.ts';
import { layoutTemplatePages, layoutStripBalloons, imageToPage, pageToImage } from '../src/comic/comicLayout.ts';
import { estimateTextWidth } from '../src/comic/exportLayout.ts';

const art = { width: 4, height: 3 };
const sizes = Array(8).fill(art);
function draft() {
  const d = structuredClone(legacy);
  d.pageTemplates = fields.pageTemplates;
  const p = d.panels[0];
  p.crop = fields.crop;
  p.letteringPlacement = fields.letteringPlacement;
  p.dialogues[0].balloon = fields.balloon;
  return d;
}

test('legacy pages and editor choices remain unchanged', () => {
  assert.ok(isDraft(legacy));
  assert.equal(panelLetteringPlacement(legacy.panels[0]), 'BELOW');
  assert.equal(letteringPlacements.length, 4);
  assert.deepEqual(layoutTemplatePages(legacy, 'CN_PAGE', sizes), []);
  assert.deepEqual(composeReadingPages(legacy.panels).map(p => [p.layout, p.panels.length]),
    [['opening', 3], ['closing', 3], ['pair', 2]]);
});

test('same lettering fields as Go and invalid boundaries', () => {
  const d = draft();
  assert.ok(isDraft(d));
  for (const ids of [[], ['FIVE_ACTION'], ['FIVE_ACTION', 'FOUR_TALL'], ['constructor'], null])
    assert.equal(isDraft({ ...d, pageTemplates: ids }), false);
  const p = d.panels[0];
  for (const crop of [null, { x: 0, y: NaN, zoom: 1 }, { ...fields.crop, zoom: 5 }]) {
    p.crop = crop;
    assert.equal(isDraft(d), false);
  }
  p.crop = fields.crop;
  for (const b of [null, { x: 0, y: 0, tailX: 0 }, { x: NaN, y: 0 }, { x: 1.51, y: 0 },
    { ...fields.balloon, tailY: Infinity }, { ...fields.balloon, shape: 'OTHER' }, { ...fields.balloon, z: 0 }]) {
    p.dialogues[0].balloon = b;
    assert.equal(isDraft(d), false);
  }
});

test('convex in-page polygons have a separating edge for every pair and mirror in place', () => {
  const counts = { ONE_FULL: 1, TWO_STACK: 2, THREE_OPEN: 3, THREE_CLOSE: 3,
    FOUR_SLANT: 4, FOUR_TALL: 4, FIVE_SLANT: 5, FIVE_ACTION: 5 };
  assert.deepEqual(Object.keys(pageTemplates).sort(), Object.keys(counts).sort());
  function edges(poly) {
    return poly.map(({ x, y }, i) => {
      const next = poly[(i + 1) % poly.length];
      return p => (next.x - x) * (p.y - y) - (next.y - y) * (p.x - x);
    });
  }
  const apart = (a, b) => edges(a).some(side => b.every(p => side(p) <= 0));
  for (const [id, polys] of Object.entries(pageTemplates)) {
    assert.equal(polys.length, counts[id]);
    for (const [i, poly] of polys.entries()) {
      assert.ok(poly.every(p => p.x >= 0 && p.x <= 1200 && p.y >= 0 && p.y <= 1700));
      edges(poly).forEach((side, j) => assert.ok(side(poly[(j + 2) % poly.length]) > 0));
      for (const other of polys.slice(i + 1)) assert.ok(apart(poly, other) || apart(other, poly), id);
      assert.deepEqual(templatePolygons(id, true)[i], poly.map(p => ({ x: 1200 - p.x, y: p.y })));
    }
  }
});

test('cover coordinates invert, tail has one closed contour', () => {
  const d = draft();
  const page = layoutTemplatePages(d, 'CN_PAGE', sizes)[0];
  const { image, box } = page.cells[0];
  assert.equal(image.width, box.width * 4);
  assert.equal(image.y + image.height, box.y + box.height);
  const p = { x: 0.22, y: -0.31 };
  const q = pageToImage(imageToPage(p, image), image);
  assert.ok(Math.hypot(q.x - p.x, q.y - p.y) < 1e-10);
  assert.match(page.balloons[0].path, /^M[^MZ]+A[^MZ]+Q[^MZ]+Q[^MZ]+Z$/);
  assert.deepEqual(page.cells[3].bleedEdges, [false, false, true, true]);
});

test('eight automatic lines stagger in reading order without overlaps', () => {
  const d = draft();
  const p = d.panels[0];
  p.dialogues = Array.from({ length: 8 }, (_, i) => ({ id: String(i), kind: 'SPEECH', text: '第' + i + '句对白。' }));
  for (const preset of ['CN_PAGE', 'JP_PAGE']) {
    const page = layoutTemplatePages(d, preset, sizes)[0];
    const list = page.balloons.filter(b => b.panelId === p.id);
    assert.deepEqual(list.map(b => b.lines.join('')), p.dialogues.map(l => l.text));
    assert.equal(list[0].x < 600, preset === 'CN_PAGE');
    for (const [i, a] of list.entries()) {
      for (const b of list.slice(i + 1)) {
        assert.ok(a.y < b.y);
        assert.ok(Math.abs(a.x - b.x) >= a.rx + b.rx || b.y - a.y >= a.ry + b.ry);
      }
    }
  }
});

test('strip preserves characters, explicit breaks, punctuation and ellipse corners', () => {
  const panel = draft().panels[0];
  for (const text of ['文字测试，真的。'.repeat(62) + '结束了！', 'hello world\n\n再见！', '字'.repeat(500)]) {
    panel.dialogues = [{ id: 'a', text, kind: 'SPEECH' }, { text: '  ' }];
    const list = layoutStripBalloons(panel, art, 760);
    assert.deepEqual(list, layoutStripBalloons(panel, art, 760));
    assert.equal(list.length, 1);
    const b = list[0];
    assert.equal(b.lines.join(''), text.replaceAll('\n', ''));
    if (text.includes('\n')) assert.ok(b.lines.includes(''));
    assert.ok(b.fontSize >= 22 * 0.7 && b.rx <= 380 && b.ry <= 285);
    for (const [i, row] of b.lines.entries()) {
      assert.doesNotMatch(row, /^[，。！？、：；」』）…]/);
      const dy = (Math.abs(i - (b.lines.length - 1) / 2) + 0.5) * b.lineHeight;
      const dx = estimateTextWidth(row, `700 ${b.fontSize}px`) / 2;
      assert.ok((dx / b.rx) ** 2 + (dy / b.ry) ** 2 <= 1);
    }
  }
});

test('automatic placement reserves later manual positions and preserves dialogue order', () => {
  const panel = draft().panels[0];
  panel.dialogues = [
    { id: 'a', kind: 'SPEECH', text: '有人吗？' },
    { id: 'b', kind: 'SFX', text: '咚', balloon: { x: 0.1, y: 0.1 } },
    { id: 'c', kind: 'NARRATION', text: '入夜', balloon: { x: 0.5, y: 0.6 } },
    { id: 'd', kind: 'SPEECH', text: '糟了', balloon: { x: 0.5, y: 0.8, shape: 'INNER' } },
  ];
  const list = layoutStripBalloons(panel, art, 760);
  assert.deepEqual(list.map(b => b.shape), ['ELLIPSE', 'SHOUT', 'BOX', 'INNER']);
  for (const b of list) assert.match(b.path, /^M[^MZ]+Z$/);
  const [a, b] = list;
  assert.ok(Math.abs(a.x - b.x) >= a.rx + b.rx || Math.abs(a.y - b.y) >= a.ry + b.ry);
});

test('short speech prefers clauses and balanced word boundaries at base size', () => {
  const panel = draft().panels[0];
  for (const expected of [
    ['学姐，', '社团还招人吗？'],
    ['再晚一点，', '光就跑了。'],
    ['你在这儿绕了两圈。', '要进来看看吗？'],
    ['招啊。', '那你敢不敢', '跟我去拍日落？'],
    ['我在这个摊位前，', '已经绕了两圈。'],
    ['我本来练过开场白。'],
  ]) {
    panel.dialogues = [{ id: 'a', kind: 'SPEECH', text: expected.join('') }];
    const [b] = layoutStripBalloons(panel, art, 760, estimateTextWidth);
    assert.equal(b.fontSize, 32);
    assert.deepEqual(b.lines, expected);
  }
});

test('default crop favors the upper image and speech stays low in both directions', () => {
  const d = draft();
  const panel = d.panels[0];
  delete panel.crop;
  panel.dialogues = [{ id: 'a', kind: 'SPEECH', text: '好啊。' }];
  for (const preset of ['CN_PAGE', 'JP_PAGE']) {
    const page = layoutTemplatePages(d, preset, sizes.map(() => ({ width: 1, height: 3 })))[0];
    const { box, image } = page.cells[0];
    assert.equal(image.y + image.height * 0.3, box.y + box.height / 2);
    const [b] = page.balloons;
    assert.equal(b.x < box.x + box.width / 2, preset === 'CN_PAGE');
    assert.ok(Math.abs(box.y + box.height - b.y - b.ry - 32 * 0.65) < 0.01);
  }
});

test('leading narration starts high, eight automatic balloons avoid a fixed position', () => {
  const panel = draft().panels[0];
  panel.dialogues = Array.from({ length: 8 }, (_, i) => ({
    id: String(i), kind: i < 2 ? 'NARRATION' : 'SPEECH', text: '第' + i + '句对白。',
  }));
  panel.dialogues.push({ id: 'fixed', text: '这里', kind: 'SPEECH', balloon: { x: 0.8, y: 0.9 } });
  const list = layoutStripBalloons(panel, art, 760);
  assert.equal(list[8].x, 608);
  assert.equal(list[8].y, 513);
  assert.ok(list[0].y < 100 && list[1].y < 200 && list[7].y > 470);
  for (const [i, a] of list.entries()) {
    for (const b of list.slice(i + 1)) {
      if (b !== list[8]) assert.ok(a.y < b.y);
      assert.ok(Math.abs(a.x - b.x) >= a.rx + b.rx || Math.abs(a.y - b.y) >= a.ry + b.ry);
    }
  }
});

test('ellipse tail root stays proportional to font size', () => {
  const panel = draft().panels[0];
  for (const text of ['好', '我在这个摊位前，已经绕了两圈。']) {
    panel.dialogues = [{ id: 'a', kind: 'SPEECH', text, balloon: { x: 0.5, y: 0.5, tailX: 0.8, tailY: 1 } }];
    const [b] = layoutStripBalloons(panel, art, 760);
    const [start, arc, , end] = b.path.split(/[MAQZ]/).filter(Boolean);
    const [x, y] = start.trim().split(' ').map(Number);
    const [u, v] = arc.trim().split(' ').slice(-2).map(Number);
    assert.ok(Math.abs(Math.hypot(x - u, y - v) - b.fontSize * 1.1) < 0.01);
    assert.ok(end.trim().endsWith(start.trim()));
  }
});
