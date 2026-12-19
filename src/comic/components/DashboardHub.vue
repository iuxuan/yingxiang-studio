<script setup lang="ts">
import { computed, ref } from 'vue';
import { styleOptions, panelArtIndex, type ComicDraft, type Step, type StylePreset } from '../draft.ts';
import { currentReadingPreset, readingPresets, type ReadingPreset } from '../reading.ts';
import { useDockWave, useMagicBentoGrid, useMagnetHandlers, useTiltHandlers } from '../../ui/motion.ts';
import AssetTile from './AssetTile.vue';
import Icon from './WorkbenchIcon.vue';

export interface SavedProjectSummary {
  id: string;
  title: string;
  version: number;
  updatedAt: string;
}

const props = defineProps<{
  draft: ComicDraft;
  dirty: boolean;
  saveLabel: string;
  signedIn: boolean;
  username?: string;
  savedProjects?: SavedProjectSummary[];
}>();

const emit = defineEmits<{
  navigate: [step: Step];
  create: [];
  openProjects: [];
  openSettings: [];
  openExport: [];
  openHelp: [];
  exportJson: [];
  openAuth: [];
  openProject: [id: string];
  applyStyle: [payload: { stylePreset: StylePreset; readingPreset: ReadingPreset }];
}>();

const filledPanels = computed(() =>
  props.draft.panels.filter(p => p.action.trim() && p.scene.trim() && p.narrative.trim()).length,
);

const activeStyleName = computed(() =>
  (styleOptions.find(s => s.id === props.draft.stylePreset)?.name ?? '3D 半写实二次元').replace(/\s*·\s*/g, ' '),
);

const activeReadingName = computed(
  () => readingPresets.find(r => r.id === currentReadingPreset(props.draft))?.name ?? '国漫彩页',
);

const heroTitle = '用 AI 创作你的短篇漫画';
const heroChars = Array.from(heroTitle);

const bentoRef = ref<HTMLElement | null>(null);
const currentCardRef = ref<HTMLElement | null>(null);
const dockRef = ref<HTMLElement | null>(null);

const bentoMotion = useMagicBentoGrid(bentoRef, { proximity: 155, smoothing: 0.22 });
const currentSpotlight = useMagicBentoGrid(currentCardRef, { proximity: 180, smoothing: 0.24 });
const { onTiltMove, onTiltLeave } = useTiltHandlers({ maxTilt: 7, parallax: 8 });
const { onMagnetMove, onMagnetLeave } = useMagnetHandlers(6);
const { onDockMove, onDockLeave } = useDockWave(dockRef, 155);

const outlineBars = [
  { h: 42, beat: '起' },
  { h: 56, beat: '' },
  { h: 68, beat: '承' },
  { h: 58, beat: '' },
  { h: 86, beat: '转' },
  { h: 96, beat: '' },
  { h: 74, beat: '合' },
  { h: 62, beat: '' },
];

const workflowSteps = [
  {
    id: 'story',
    num: '01',
    title: '构思与大纲',
    action: () => emit('navigate', 'story'),
  },
  {
    id: 'characters',
    num: '02',
    title: '角色设定与四视图',
    action: () => emit('navigate', 'characters'),
  },
  {
    id: 'storyboard',
    num: '03',
    title: '分镜脚本与出图',
    action: () => emit('navigate', 'storyboard'),
  },
  {
    id: 'reader',
    num: '04',
    title: '沉浸阅读预览',
    action: () => emit('navigate', 'reader'),
  },
] as const;

const styleTemplates: {
  id: StylePreset;
  reading: ReadingPreset;
  name: string;
  tag: string;
  image: string;
}[] = [
  {
    id: 'CN_COLOR_CLEARLINE',
    reading: 'CN_PAGE',
    name: '国漫清线彩页',
    tag: '左到右彩页',
    image: '/assets/showcase/cn-page-1.jpg',
  },
  {
    id: 'KR_COLOR_WEBTOON',
    reading: 'KR_STRIP',
    name: '韩漫细线条漫',
    tag: '竖屏长条',
    image: '/assets/showcase/kr-strip-1.jpg',
  },
  {
    id: 'JP_MONO_TONE',
    reading: 'JP_PAGE',
    name: '日漫黑白网点',
    tag: '右到左翻页',
    image: '/assets/showcase/jp-page-1.jpg',
  },
  {
    id: 'ANIME_3D',
    reading: 'CN_PAGE',
    name: '3D 半写实二次元',
    tag: '电影光影',
    image: '/assets/showcase/3d-page-1.jpg',
  },
];

const quickTools = computed(() => [
  {
    id: 'new',
    title: '新建作品',
    icon: 'plus',
    action: () => emit('create'),
  },
  {
    id: 'anchors',
    title: '场景与道具',
    icon: 'scene',
    action: () => emit('navigate', 'storyboard'),
  },
  {
    id: 'presets',
    title: '画风与版式',
    icon: 'palette',
    action: () => emit('openSettings'),
  },
  {
    id: 'export',
    title: '导出 PNG / PDF',
    icon: 'download',
    action: () => emit('openExport'),
  },
  {
    id: 'backup',
    title: '下载 JSON 备份',
    icon: 'upload',
    action: () => emit('exportJson'),
  },
  {
    id: 'guide',
    title: '创作指南',
    icon: 'help',
    action: () => emit('openHelp'),
  },
  {
    id: 'account',
    title: props.signedIn ? (props.username || '已登录账号') : '登录账号',
    icon: 'user',
    action: () => (props.signedIn ? emit('openProjects') : emit('openAuth')),
  },
]);
</script>

<template>
  <div class="hub-page">
    <div class="hub-container">
      <!-- Kinetic BlurText Hero + Magnetic CTA -->
      <section class="hub-hero" aria-labelledby="hub-title">
        <div class="hub-hero-head">
          <h1 id="hub-title" class="rb-blur-title" :aria-label="heroTitle">
            <span
              v-for="(ch, idx) in heroChars"
              :key="idx"
              class="rb-blur-char"
              :style="{ '--char-i': idx }"
              aria-hidden="true"
            >{{ ch === ' ' ? '\u00A0' : ch }}</span>
          </h1>
          <div class="hub-hero-actions">
            <button
              type="button"
              class="wb-button primary hub-primary-btn rb-magnet rb-glare-btn"
              @pointermove="onMagnetMove"
              @pointerleave="onMagnetLeave"
              @click="emit('navigate', 'characters')"
            >
              <span>进入创作工作台</span>
              <Icon name="arrow" :size="16" />
            </button>
            <button type="button" class="wb-button hub-secondary-btn" @click="emit('create')">
              <Icon name="plus" :size="15" />
              <span>新建作品</span>
            </button>
          </div>
        </div>
      </section>

      <!-- Current Active Work Card (Spotlight Edge Glow) -->
      <section
        ref="currentCardRef"
        class="hub-section"
        aria-labelledby="hub-current-heading"
        @pointermove="currentSpotlight.onPointerMove"
        @pointerleave="currentSpotlight.onPointerLeave"
      >
        <div class="hub-section-head">
          <h2 id="hub-current-heading">继续当前作品</h2>
          <button type="button" class="hub-text-link" @click="emit('openProjects')">
            <span>管理全部作品</span>
            <Icon name="chevron" :size="14" />
          </button>
        </div>

        <div class="hub-current-card rb-spotlight-surface" data-bento-card>
          <button
            type="button"
            class="hub-current-thumb"
            aria-label="打开当前作品分镜"
            @click="emit('navigate', 'storyboard')"
          >
            <AssetTile
              :preset="draft.samplePreset"
              :generated="draft.panels[0]?.generatedImage"
              :index="panelArtIndex(draft.panels[0]!)"
              :label="draft.title || '当前漫画封面'"
            />
          </button>
          <div class="hub-current-body">
            <div class="hub-current-title-row">
              <strong>《{{ draft.title || '未命名漫画' }}》</strong>
              <span class="hub-status-text" :class="{ unsaved: dirty }">
                {{ dirty ? '未保存' : saveLabel }}
              </span>
            </div>
            <p class="hub-current-brief">
              {{ draft.storyBrief || '写下你的故事梗概，开始八格创作。' }}
            </p>
            <p class="hub-current-meta">
              {{ activeStyleName }} · {{ activeReadingName }} · {{ draft.characters.length }} 位角色 · {{ filledPanels }} / {{ draft.panels.length }} 格
            </p>
          </div>
          <div class="hub-current-actions">
            <button
              type="button"
              class="wb-button primary rb-magnet rb-glare-btn"
              @pointermove="onMagnetMove"
              @pointerleave="onMagnetLeave"
              @click="emit('navigate', 'storyboard')"
            >
              <span>继续编排</span>
              <Icon name="arrow" :size="15" />
            </button>
            <button type="button" class="wb-button" @click="emit('navigate', 'reader')">
              <Icon name="book" :size="15" />
              <span>阅读预览</span>
            </button>
          </div>
        </div>

        <div v-if="savedProjects && savedProjects.length > 1" class="hub-saved-strip" aria-label="最近保存的作品">
          <button
            v-for="item in savedProjects.slice(0, 4)"
            :key="item.id"
            type="button"
            class="hub-saved-chip"
            :class="{ active: item.id === draft.id }"
            @click="emit('openProject', item.id)"
          >
            <Icon name="folder" :size="14" />
            <span>{{ item.title || '未命名漫画' }}</span>
            <small>v{{ item.version }}</small>
          </button>
        </div>
      </section>

      <!-- Magic Bento 4-Step Kinetic Workflow Cards -->
      <section class="hub-section" aria-labelledby="hub-workflow-heading">
        <div class="hub-section-head">
          <h2 id="hub-workflow-heading">创作流程</h2>
        </div>
        <div
          ref="bentoRef"
          class="rb-bento-grid"
          @pointermove="bentoMotion.onPointerMove"
          @pointerleave="bentoMotion.onPointerLeave"
        >
          <button
            v-for="item in workflowSteps"
            :key="item.id"
            type="button"
            class="rb-bento-card"
            :class="`stage-${item.id}`"
            data-bento-card
            @click="bentoMotion.onCardClick($event); item.action()"
          >
            <span class="rb-bento-border" aria-hidden="true" />
            <span class="rb-bento-spotlight" aria-hidden="true" />
            <span class="rb-bento-ripple" aria-hidden="true" />

            <!-- Living Micro-Visual Stage -->
            <span class="rb-bento-stage" aria-hidden="true">
              <!-- 01: Live 8-beat story arc waveform -->
              <template v-if="item.id === 'story'">
                <span class="rb-stage-bars">
                  <span
                    v-for="(bar, bi) in outlineBars"
                    :key="bi"
                    class="rb-bar-col"
                    :style="{ '--bar-h': `${bar.h}%`, '--bar-i': bi }"
                  >
                    <i class="rb-bar-fill" />
                    <em v-if="bar.beat">{{ bar.beat }}</em>
                  </span>
                </span>
              </template>

              <!-- 02: Real 4-view character turnaround light table -->
              <template v-else-if="item.id === 'characters'">
                <span class="rb-stage-turnaround">
                  <img src="/assets/comic/zhixia-3d-turnaround.jpg" alt="" loading="eager" decoding="async">
                </span>
              </template>

              <!-- 03: Layered 3D storyboard frames fanning apart on hover -->
              <template v-else-if="item.id === 'storyboard'">
                <span class="rb-stage-stack">
                  <span class="rb-stack-card back">
                    <img src="/assets/showcase/cn-page-1.jpg" alt="" loading="eager" decoding="async">
                  </span>
                  <span class="rb-stack-card front">
                    <img src="/assets/showcase/3d-page-1.jpg" alt="" loading="eager" decoding="async">
                  </span>
                  <span class="rb-stack-bubble">第 01 格</span>
                </span>
              </template>

              <!-- 04: Open manga book spread gliding on hover -->
              <template v-else>
                <span class="rb-stage-spread">
                  <span class="rb-spread-page left">
                    <img src="/assets/showcase/jp-page-1.jpg" alt="" loading="eager" decoding="async">
                  </span>
                  <span class="rb-spread-page right">
                    <img src="/assets/showcase/kr-strip-1.jpg" alt="" loading="eager" decoding="async">
                  </span>
                </span>
              </template>
            </span>

            <span class="rb-bento-foot">
              <span class="rb-bento-meta">
                <span class="rb-bento-num">{{ item.num }}</span>
                <strong>{{ item.title }}</strong>
              </span>
              <Icon name="arrowUpRight" :size="16" class="rb-bento-arrow" />
            </span>
          </button>
        </div>
      </section>

      <!-- Visual 4-Style Showcase (TiltedCard + Specular Glare) -->
      <section class="hub-section" aria-labelledby="hub-styles-heading">
        <div class="hub-section-head">
          <h2 id="hub-styles-heading">四种画风预设</h2>
        </div>
        <div class="hub-style-grid">
          <button
            v-for="style in styleTemplates"
            :key="style.id"
            type="button"
            class="hub-style-card rb-tilt-card"
            :class="{ active: draft.stylePreset === style.id }"
            @pointermove="onTiltMove"
            @pointerleave="onTiltLeave"
            @click="emit('applyStyle', { stylePreset: style.id, readingPreset: style.reading })"
          >
            <div class="hub-style-thumb">
              <img :src="style.image" :alt="style.name" loading="lazy" decoding="async">
              <span class="rb-tilt-glare" aria-hidden="true" />
            </div>
            <div class="hub-style-meta">
              <span class="hub-style-copy">
                <strong>{{ style.name }}</strong>
                <small>{{ style.tag }}</small>
              </span>
              <Icon name="arrowUpRight" :size="15" />
            </div>
          </button>
        </div>
      </section>

      <!-- React Bits Dock-Inspired Floating Studio Tool Dock -->
      <section class="hub-section" aria-labelledby="hub-tools-heading">
        <div class="hub-section-head">
          <h2 id="hub-tools-heading">快捷工具</h2>
        </div>
        <div
          ref="dockRef"
          class="rb-dock"
          @pointermove="onDockMove"
          @pointerleave="onDockLeave"
        >
          <button
            v-for="tool in quickTools"
            :key="tool.id"
            type="button"
            class="rb-dock-item"
            data-dock-item
            @click="tool.action()"
          >
            <Icon :name="tool.icon" :size="15" />
            <span>{{ tool.title }}</span>
          </button>
        </div>
      </section>
    </div>
  </div>
</template>
