<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue';
import type { Balloon, ComicDraft, Panel } from '../draft.ts';
import type { Point } from '../pageTemplates.ts';
import { imageToPage, type LayoutBalloon, type Rect } from '../comicLayout.ts';
import { cropTravel, moveBalloon, moveCrop, resetBalloons, usesCells } from '../lettering.ts';
import ComicPage from './ComicPage.vue';

const props = defineProps<{ draft: ComicDraft; panel: Panel }>();
const page = ref<InstanceType<typeof ComicPage>>();
const selected = ref('');
const framing = ref(false);
const paged = computed(() => usesCells(props.draft));
const shapes = { ELLIPSE: '椭圆', BOX: '方框', SHOUT: '爆炸', INNER: '内心' } as const;
let ignoreRangeInput = false;
const slider = shallowRef<{ id: number; element: HTMLInputElement }>();
const preview = shallowRef<Panel>();
const panelView = computed(() => preview.value ?? props.panel);
const draftView = computed(() => preview.value ? {
  ...props.draft, panels: props.draft.panels.map(p => p.id === props.panel.id ? panelView.value : p),
} : props.draft);
const active = computed(() => page.value?.layout.balloons.find(b => b.dialogueId === selected.value));
const zero = { x: 0, y: 0 };

type Target = { box: Rect; image: Rect; bubble?: LayoutBalloon; tail?: boolean };
function changed({ box, image, bubble, tail }: Target, delta: Point, zoom?: number): Panel {
  const panel = props.panel;
  if (!bubble) return { ...panel, crop: moveCrop(box, image, panel.crop?.zoom ?? 1, delta, zoom) };
  const origin = tail ? bubble.tail! : bubble;
  return { ...panel, dialogues: panel.dialogues.map(line => line.id === bubble.dialogueId
    ? { ...line, balloon: moveBalloon(line.balloon, origin, delta, image, tail) } : line) };
}

function commit(panel: Panel) {
  if (panel.dialogues !== props.panel.dialogues) props.panel.dialogues = panel.dialogues;
  else if (panel.crop) props.panel.crop = panel.crop;
}

function customize(update: (value: Balloon, bubble: LayoutBalloon, image: Rect) => void) {
  const bubble = active.value, cell = page.value?.layout.cells[0];
  if (!bubble || !cell || drag.value) return;
  const line = props.panel.dialogues.find(d => d.id === bubble.dialogueId)!;
  const value = line.balloon ? { ...line.balloon } : moveBalloon(undefined, bubble, zero, cell.image);
  update(value, bubble, cell.image);
  line.balloon = value;
}

function toggleTail() {
  customize((value, b, image) => {
    if (value.tailX !== undefined) {
      delete value.tailX;
      delete value.tailY;
    } else {
      const center = imageToPage({ x: 0.5, y: 0.5 }, page.value!.layout.cells[0]!.box);
      Object.assign(value, moveBalloon(value, b, {
        x: Math.sign(center.x - b.x) * b.rx * 0.6,
        y: (b.y > center.y ? -1 : 1) * (b.ry + 48),
      }, image, true));
    }
  });
}

const drag = shallowRef<{
  id: number; element: SVGGraphicsElement; inverse: DOMMatrix; start: Point;
  target: Target; view: string;
}>();
function begin(e: PointerEvent, cell: Target, bubble?: LayoutBalloon, tail = false) {
  if (slider.value || drag.value || e.button !== 0 || !e.isPrimary) return;
  const element = e.currentTarget as SVGGraphicsElement;
  const inverse = element.ownerSVGElement?.getScreenCTM()?.inverse();
  if (!inverse || !Number.isFinite(inverse.a)) return;
  element.setPointerCapture(e.pointerId);
  element.focus({ preventScroll: true });
  if (bubble) selected.value = bubble.dialogueId;
  drag.value = { id: e.pointerId, element, inverse, target: { ...cell, bubble, tail },
    start: new DOMPoint(e.clientX, e.clientY).matrixTransform(inverse), view: page.value!.layout.viewBox };
}

function move(e: PointerEvent) {
  const d = drag.value;
  if (!d || d.id !== e.pointerId) return;
  const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(d.inverse);
  const delta = { x: p.x - d.start.x, y: p.y - d.start.y };
  if (!delta.x && !delta.y) {
    preview.value = undefined;
  } else if (!d.target.bubble) {
    const travel = cropTravel(d.target.box, d.target.image, delta);
    d.start = { x: p.x - travel.x, y: p.y - travel.y };
    preview.value = travel.x || travel.y ? changed(d.target, travel) : undefined;
  } else {
    preview.value = changed(d.target, delta);
  }
}

function cancel() {
  const d = drag.value;
  const range = slider.value;
  if (range) ignoreRangeInput = true;
  slider.value = undefined;
  drag.value = undefined;
  preview.value = undefined;
  if (range?.element.hasPointerCapture(range.id)) range.element.releasePointerCapture(range.id);
  if (d?.element.hasPointerCapture(d.id)) d.element.releasePointerCapture(d.id);
}
function end(e: PointerEvent) {
  if (drag.value?.id !== e.pointerId && slider.value?.id !== e.pointerId) return;
  move(e);
  if (preview.value) commit(preview.value);
  cancel();
}
function abort(e: PointerEvent) {
  if (drag.value?.id === e.pointerId || slider.value?.id === e.pointerId) cancel();
}
function escape(e: KeyboardEvent) {
  if (e.key === 'Escape') cancel();
}
onMounted(() => window.addEventListener('keydown', escape));
onUnmounted(() => { cancel(); window.removeEventListener('keydown', escape); });
watch([() => props.draft, () => props.draft.id, () => props.panel, paged], () => {
  cancel();
  selected.value = '';
  framing.value = false;
});

function nudge(e: KeyboardEvent, cell: Target, bubble?: LayoutBalloon, tail = false) {
  if (slider.value || drag.value || !['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(e.key)) return;
  e.preventDefault();
  const step = e.shiftKey ? 0.05 : 0.01;
  const x = Number(e.key === 'ArrowRight') - Number(e.key === 'ArrowLeft');
  const y = Number(e.key === 'ArrowDown') - Number(e.key === 'ArrowUp');
  commit(changed({ ...cell, bubble, tail }, { x: x * step * cell.image.width, y: y * step * cell.image.height }));
}
function beginZoom(e: PointerEvent) {
  if (slider.value || drag.value || e.button !== 0 || !e.isPrimary) return;
  const element = e.currentTarget as HTMLInputElement;
  element.setPointerCapture(e.pointerId);
  ignoreRangeInput = false;
  slider.value = { id: e.pointerId, element };
}
function zoom(e: Event) {
  const cell = page.value?.layout.cells[0];
  if (ignoreRangeInput) {
    (e.target as HTMLInputElement).value = String(props.panel.crop?.zoom ?? 1);
    return;
  }
  if (!cell || drag.value) return;
  const value = (e.target as HTMLInputElement).valueAsNumber;
  const next = changed(cell, zero, value);
  if (slider.value) preview.value = value === (props.panel.crop?.zoom ?? 1) ? undefined : next;
  else commit(next);
}
</script>

<template>
  <div class="lettering-editor" @pointermove="move" @pointerup="end" @pointercancel="abort" @lostpointercapture="abort">
    <ComicPage ref="page" :draft="draftView" :strip-panel="paged ? undefined : panelView"
      :focus-panel="paged ? panel.id : undefined" :fixed-view="drag?.view">
      <template #default="{ cell, balloons }">
        <polygon v-if="framing" class="handle" :points="cell.points" tabindex="0" aria-label="移动图片取景"
          @pointerdown="begin($event, cell)" @keydown="nudge($event, cell)" />
        <template v-else>
          <rect v-for="b in balloons" :key="b.dialogueId" class="handle" :class="{ chosen: selected === b.dialogueId }"
            :x="b.x - b.rx" :y="b.y - b.ry" :width="2*b.rx" :height="2*b.ry" tabindex="0"
            :aria-label="'移动气泡 ' + b.lines.join('')" @focus="selected = b.dialogueId"
            @pointerdown="begin($event, cell, b)" @keydown="nudge($event, cell, b)" />
          <circle v-if="active?.tail" class="handle tip" :cx="active.tail.x" :cy="active.tail.y" r="9"
            tabindex="0" aria-label="移动尾巴尖" @pointerdown="begin($event, cell, active, true)"
            @keydown="nudge($event, cell, active, true)" />
        </template>
      </template>
    </ComicPage>
    <div class="lettering-tools">
      <button v-if="paged" type="button" class="wb-button" :disabled="!!drag || !!slider" @click="framing = !framing">
        {{ framing ? '编辑气泡' : '取景' }}
      </button>
      <template v-if="framing">
        <input type="range" min="1" max="4" step="0.01" aria-label="取景缩放" :value="panelView.crop?.zoom ?? 1"
          @pointerdown="beginZoom" @keydown="ignoreRangeInput = false" @input="zoom">
        <button type="button" class="wb-button" :disabled="!!drag || !!slider" @click="delete panel.crop">恢复默认取景</button>
      </template>
      <template v-else>
        <template v-if="active">
          <button v-for="(label, shape) in shapes" :key="shape" type="button" class="wb-button"
            :aria-pressed="active.shape === shape" @click="customize(v => v.shape = shape)">{{ label }}</button>
          <button v-if="active.shape === 'ELLIPSE'" type="button" class="wb-button" @click="toggleTail">
            {{ active.tail ? '去掉尾巴' : '添加尾巴' }}
          </button>
          <button type="button" class="wb-button" :disabled="!!drag || !!slider"
            @click="panel.dialogues = resetBalloons(panel, selected)">恢复自动摆放</button>
        </template>
        <button v-if="panel.dialogues.some(d => d.balloon)" class="wb-button" type="button" :disabled="!!drag || !!slider"
          @click="panel.dialogues = resetBalloons(panel)">本格全部恢复自动</button>
      </template>
    </div>
  </div>
</template>

<style scoped>
.lettering-tools { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 8px; }
.lettering-tools .wb-button { padding: 4px 7px; min-height: 30px; height: auto; font-size: 12px; }
.lettering-tools input { min-width: 0; max-width: 100%; }
.lettering-tools [aria-pressed=true] { background: var(--wb-orange-soft); border-color: var(--wb-orange); }
.handle {
  fill: transparent;
  stroke: transparent;
  stroke-width: 24px;
  vector-effect: non-scaling-stroke;
  touch-action: none;
  cursor: grab;
}
.handle.chosen, .handle:focus-visible { outline: 2px solid var(--wb-orange); outline-offset: 2px; }
.handle:focus-visible { outline: 3px solid var(--wb-ink); }
.tip { fill: var(--wb-orange); }
</style>
