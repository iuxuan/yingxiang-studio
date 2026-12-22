<script setup lang="ts">
import { computed, inject, onMounted, ref, useId, watchEffect } from 'vue';
import { authKey } from '../../auth/context.ts';
import type { ComicDraft, Panel } from '../draft.ts';
import { currentReadingPreset } from '../reading.ts';
import { COMIC_FONT_FAMILY, layoutStripBalloons, layoutTemplatePages } from '../comicLayout.ts';
import { artRegion, artSize, artSources, baselineY, cellBorder, folio, lineY, measureText, placeholder } from '../comicRender.ts';

const props = defineProps<{ draft: ComicDraft; pageIndex?: number; pagePanels?: Panel[]; stripPanel?: Panel; focusPanel?: string; fixedView?: string }>();
const auth = inject(authKey, null);
const prefix = `comic-${useId()}`;
const fontsReady = ref(false);
const panels = computed(() => props.stripPanel ? [props.stripPanel] : props.pagePanels ?? props.draft.panels);
const sources = computed(() => panels.value.map(p => artSources(props.draft, p, auth?.state.user?.id)));
const dimensions = ref(new Map<string, [number, number] | null>());
onMounted(() => {
  if (document.fonts) void document.fonts.ready.then(() => { fontsReady.value = true; });
  const requested = new Set<string>();
  watchEffect(() => {
    for (const list of sources.value) {
      const source = list.find(s => dimensions.value.get(s.url) !== null);
      if (!source) continue;
      const { url } = source;
      if (requested.has(url)) continue;
      requested.add(url);
      const img = new Image();
      img.onload = () => dimensions.value.set(url, [img.naturalWidth, img.naturalHeight]);
      img.onerror = () => dimensions.value.set(url, null);
      img.src = url;
    }
  });
});
const arts = computed(() => sources.value.map(list => {
  const src = list.find(s => dimensions.value.get(s.url) !== null);
  if (!src) return;
  const size = dimensions.value.get(src.url);
  const n = src.tile === undefined ? 1 : 4;
  const width = size?.[0] ?? n, height = size?.[1] ?? n;
  const region = artRegion(src.tile, width, height);
  return { ...src, width, height, region: size ? region : undefined,
    viewBox: [region.sx, region.sy, region.sw, region.sh].join(' ') };
}));
const layout = computed(() => {
  void fontsReady.value;
  const sizes = panels.value.map((p, i) => artSize(p, arts.value[i]?.region));
  if (props.stripPanel) {
    const panel = props.stripPanel, size = sizes[0]!;
    const image = { x: 0, y: 0, width: 760, height: 760 * size.height / size.width };
    return { viewBox: `0 0 760 ${image.height}`, labels: [],
      cells: [{ panel, image, box: image, points: '', border: '', art: arts.value[0] }],
      balloons: layoutStripBalloons(panel, size, 760, measureText) };
  }
  const index = props.pageIndex ?? 0;
  const draft = props.pagePanels
    ? { ...props.draft, panels: props.pagePanels, pageTemplates: [props.draft.pageTemplates![index]!] }
    : props.draft;
  const pages = layoutTemplatePages(draft, currentReadingPreset(draft), sizes, measureText);
  const page = props.focusPanel ? pages.find(p => p.cells.some(c => c.panel.id === props.focusPanel))!
    : pages[props.pagePanels ? 0 : index]!;
  if (props.focusPanel) {
    const cell = page.cells.find(c => c.panel.id === props.focusPanel)!;
    const balloons = page.balloons.filter(b => b.panelId === props.focusPanel);
    const { x, y, width, height } = cell.box;
    const left = Math.min(x, ...balloons.map(b => Math.min(b.x - b.rx, b.tail?.x ?? b.x))) - 16;
    const top = Math.min(y, ...balloons.map(b => Math.min(b.y - b.ry, b.tail?.y ?? b.y))) - 16;
    const right = Math.max(x + width, ...balloons.map(b => Math.max(b.x + b.rx, b.tail?.x ?? b.x))) + 16;
    const bottom = Math.max(y + height, ...balloons.map(b => Math.max(b.y + b.ry, b.tail?.y ?? b.y))) + 16;
    return { viewBox: props.fixedView ?? [left, top, right-left, bottom-top].join(' '), labels: [],
      cells: [{ ...cell, art: arts.value[panels.value.indexOf(cell.panel)],
        points: cell.points.map(p => `${p.x},${p.y}`).join(' '), border: cellBorder(cell) }], balloons };
  }
  return { viewBox: '0 0 1200 1700', labels: folio(page, index + 1),
    cells: page.cells.map(c => ({ ...c, art: arts.value[panels.value.indexOf(c.panel)],
      points: c.points.map(p => `${p.x},${p.y}`).join(' '), border: cellBorder(c) })),
    balloons: page.balloons };
});
defineExpose({ layout });
</script>

<template>
  <svg class="comic-svg" :viewBox="layout.viewBox" :font-family="COMIC_FONT_FAMILY" text-anchor="middle"
    font-weight="400" style="display:block;width:100%;height:auto;background:white" direction="ltr">
    <g v-for="(cell, i) in layout.cells" :key="cell.panel.id" role="img" :data-panel-id="cell.panel.id"
      :aria-label="[cell.panel.narrative, ...cell.panel.dialogues.map(d => d.text)].filter(Boolean).join(' ') || '漫画分镜'">
      <clipPath v-if="cell.points" :id="`${prefix}-${i}`"><polygon :points="cell.points" /></clipPath>
      <g :clip-path="cell.points ? `url(#${prefix}-${i})` : undefined">
        <svg v-if="cell.art" :visibility="cell.art.region ? undefined : 'hidden'" v-bind="cell.image" :viewBox="cell.art.viewBox" overflow="hidden">
          <image :href="cell.art.url" :width="cell.art.width" :height="cell.art.height" />
        </svg>
        <template v-else>
          <rect v-bind="cell.box" fill="#f0eeeb" />
          <text :x="cell.box.x + cell.box.width / 2" :y="baselineY(cell.box.y + cell.box.height / 2, 30)" font-size="30" fill="#55514c">{{ placeholder(cell.panel) }}</text>
        </template>
      </g>
      <path v-if="cell.border" :d="cell.border" stroke="#111" stroke-width="5" fill="none" />
    </g>
    <text v-for="label in layout.labels" :key="label.text" :x="label.x" :y="label.y" font-size="20"
      fill="white" stroke="#111" stroke-width="2" paint-order="stroke">{{ label.text }}</text>
    <g v-for="b in layout.balloons" :key="b.dialogueId" :data-dialogue-id="b.dialogueId" aria-hidden="true">
      <path :d="b.path" :fill="b.shape === 'INNER' ? 'black' : 'white'" stroke="black" stroke-width="4.5" />
      <text v-for="(line, i) in b.lines" :key="i" :x="b.x" :y="lineY(b, i)"
        :font-size="b.fontSize" font-weight="700" style="white-space:pre" :fill="b.shape === 'INNER' ? 'white' : 'black'">{{ line }}</text>
    </g>
    <slot :cell="layout.cells[0]!" :balloons="layout.balloons" />
  </svg>
</template>
