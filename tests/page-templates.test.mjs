import test from 'node:test';
import assert from 'node:assert/strict';
import samples from '../backend/internal/project/testdata/campus-layout.json' with { type: 'json' };
import legacy from '../backend/internal/project/testdata/draft.json' with { type: 'json' };
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';
import { isDraft } from '../src/comic/draft.ts';
import { pageTemplates, replacePageTemplate, validPageTemplates } from '../src/comic/pageTemplates.ts';
import { pagedReadingPages, composeReadingPages } from '../src/comic/reading.ts';
import { applyStudioLaunchSeed } from '../src/landing/handoff.ts';
import { layoutStripBalloons, layoutTemplatePages } from '../src/comic/comicLayout.ts';

test('穷举八格组合逐页替换，保留前缀并拒绝超额选项', () => {
  function visit(ids, left) {
    if (left) {
      for (const [key, cells] of Object.entries(pageTemplates)) {
        if (cells.length <= left) visit([...ids, key], left - cells.length);
      }
      return;
    }
    Object.freeze(ids);
    let available = 8;
    ids.forEach((current, i) => {
      for (const [key, cells] of Object.entries(pageTemplates)) {
        const result = replacePageTemplate(ids, i, key);
        assert.ok(validPageTemplates(result));
        assert.deepEqual(result.slice(0, i), ids.slice(0, i));
        if (cells.length > available) assert.equal(result, ids);
        else assert.equal(result[i], key);
        if (cells.length === pageTemplates[current].length) assert.deepEqual(result.slice(i + 1), ids.slice(i + 1));
      }
      available -= pageTemplates[current].length;
    });
  }
  visit([], 8);
  assert.deepEqual(replacePageTemplate(['THREE_OPEN', 'FOUR_TALL', 'ONE_FULL'], 0, 'FIVE_ACTION'),
    ['FIVE_ACTION', 'ONE_FULL', 'TWO_STACK']);
});

test('旧稿切换版式不补模板，两套样例与 Go 夹具一致且气泡不重叠', () => {
  const old = structuredClone(legacy);
  applyStudioLaunchSeed(old, { readingPreset: 'JP_PAGE' });
  assert.ok(!('pageTemplates' in old));
  assert.deepEqual(pagedReadingPages(old), composeReadingPages(old.panels));
  const square = { width: 1, height: 1 };
  for (const fixture of samples) {
    const d = createCampusSampleDraft(fixture.samplePreset);
    assert.ok(isDraft(d) && isDraft(fixture));
    assert.equal(d.format, 'VERTICAL_STRIP');
    const staging = draft => draft.panels.map(p => [p.crop, p.dialogues[0].balloon]);
    assert.deepEqual(staging(d), staging(fixture));
    assert.deepEqual(pagedReadingPages(d).map(p => p.panels.length), [5, 3]);
    d.panels.forEach((p, i) => {
      assert.ok(p.crop);
      const [b] = layoutStripBalloons(p, square, 760);
      if (i === 4) return assert.equal(b, undefined);
      assert.equal(b.shape, [0, 2].includes(i) ? 'BOX' : 'ELLIPSE');
      assert.equal(!!b.tail, b.shape === 'ELLIPSE');
    });
    for (const preset of ['CN_PAGE', 'JP_PAGE']) {
      applyStudioLaunchSeed(d, { readingPreset: 'KR_STRIP' });
      applyStudioLaunchSeed(d, { readingPreset: preset });
      assert.deepEqual(d.pageTemplates, ['FIVE_SLANT', 'THREE_CLOSE']);
      for (const { balloons } of layoutTemplatePages(d, preset, Array(8).fill(square))) {
        balloons.forEach((a, i) => {
          for (const b of balloons.slice(i + 1)) {
            assert.ok(Math.abs(a.x - b.x) >= a.rx + b.rx || Math.abs(a.y - b.y) >= a.ry + b.ry);
          }
        });
      }
    }
  }
});
