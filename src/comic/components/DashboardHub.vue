<script setup lang="ts">
import { computed } from 'vue';
import { styleOptions, panelArtIndex, type ComicDraft, type Step, type StylePreset } from '../draft.ts';
import { currentReadingPreset, readingPresets, type ReadingPreset } from '../reading.ts';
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

const activeStyleName = computed(
  () => styleOptions.find(s => s.id === props.draft.stylePreset)?.name ?? '3D · 半写实二次元',
);

const activeReadingName = computed(
  () => readingPresets.find(r => r.id === currentReadingPreset(props.draft))?.name ?? '国漫彩页',
);

const createCards = [
  {
    id: 'new',
    title: '新建漫画作品',
    desc: '开启一篇全新的八格短篇，随时云端或本地保存草稿。',
    icon: 'plus',
    tone: 'orange',
    action: () => emit('create'),
  },
  {
    id: 'story',
    title: '构思与大纲',
    desc: '写下故事梗概，AI 自动规划起承转合八格结构与节奏。',
    icon: 'note',
    tone: 'amber',
    action: () => emit('navigate', 'story'),
  },
  {
    id: 'storyboard',
    title: '分镜脚本与出图',
    desc: '编排景别、动作与独立对白，逐格排队生成并对比采用。',
    icon: 'panels',
    tone: 'rose',
    action: () => emit('navigate', 'storyboard'),
  },
  {
    id: 'reader',
    title: '沉浸阅读预览',
    desc: '在国漫翻页、韩漫长条与日漫右翻三种版式间实时预览。',
    icon: 'book',
    tone: 'indigo',
    action: () => emit('navigate', 'reader'),
  },
  {
    id: 'export',
    title: '高清成片导出',
    desc: '一键导出高清长条 PNG、分页 PNG、多页 PDF 与完整备份包。',
    icon: 'download',
    tone: 'teal',
    action: () => emit('openExport'),
  },
];

const libraryCards = [
  {
    id: 'characters',
    title: '角色设定与四视图',
    desc: '锁定脸部与正/左/背/右四视图版本，换装与多角度不崩脸。',
    icon: 'people',
    tone: 'violet',
    action: () => emit('navigate', 'characters'),
  },
  {
    id: 'anchors',
    title: '场景与道具锚定',
    desc: '复用核心场景与道具参考，逐格勾选可见或遮挡防穿帮。',
    icon: 'scene',
    tone: 'sky',
    action: () => emit('navigate', 'storyboard'),
  },
  {
    id: 'presets',
    title: '画风与阅读预设',
    desc: '自由切换国漫、韩漫、日漫黑白网点与 3D 半写实表现力。',
    icon: 'palette',
    tone: 'pink',
    action: () => emit('openSettings'),
  },
];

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

const supportCards = [
  {
    id: 'guide',
    title: '四步创作指南',
    desc: '了解构思、角色锁定、分镜出图与导出的完整工作流。',
    icon: 'help',
    tone: 'orange',
    action: () => emit('openHelp'),
  },
  {
    id: 'backup',
    title: '下载 JSON 备份',
    desc: '将当前作品设定、分镜与对白导出到本地随时恢复。',
    icon: 'upload',
    tone: 'slate',
    action: () => emit('exportJson'),
  },
  {
    id: 'account',
    title: props.signedIn ? `${props.username || '已登录账号'}` : '登录或注册账号',
    desc: props.signedIn ? '管理云端作品、完整 ZIP 备份包与多设备同步。' : '登录后开启云端保存、多作品管理与真实 AI 生图。',
    icon: 'user',
    tone: 'emerald',
    action: () => (props.signedIn ? emit('openProjects') : emit('openAuth')),
  },
];
</script>

<template>
  <div class="hub-page">
    <div class="hub-container">
      <!-- Left-aligned Hero Intro (Anifusion /dashboard/ cadence) -->
      <section class="hub-hero" aria-labelledby="hub-title">
        <h1 id="hub-title">用 AI 创作你的短篇漫画</h1>
        <p class="hub-subtitle">
          定好主角四视图、写下剧情分镜、独立排版对白并导出高清成片，全部在浏览器中完成。
        </p>
        <div class="hub-hero-actions">
          <button type="button" class="wb-button primary hub-primary-btn" @click="emit('navigate', 'characters')">
            <span>进入创作工作台</span>
            <Icon name="arrow" :size="16" />
          </button>
          <button type="button" class="wb-button hub-secondary-btn" @click="emit('create')">
            <Icon name="plus" :size="15" />
            <span>新建作品</span>
          </button>
          <span class="hub-hero-note">
            {{ signedIn ? `已登录 ${username} · 云端同步已就绪` : '访客模式免费体验 · 无需配置即可开始' }}
          </span>
        </div>
      </section>

      <!-- Current Active Work Card -->
      <section class="hub-section" aria-labelledby="hub-current-heading">
        <div class="hub-section-head">
          <div>
            <h2 id="hub-current-heading">继续当前作品</h2>
            <p>一键回到上次编辑的进度，或在阅读器中预览成片。</p>
          </div>
          <button type="button" class="hub-text-link" @click="emit('openProjects')">
            <span>管理全部作品</span>
            <Icon name="chevron" :size="14" />
          </button>
        </div>

        <div class="hub-current-card">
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
              <span class="hub-status-pill" :class="{ unsaved: dirty }">
                {{ dirty ? '未保存修改' : saveLabel }}
              </span>
            </div>
            <p class="hub-current-brief">
              {{ draft.storyBrief || '写下你的故事梗概，让角色走进每一格画面。' }}
            </p>
            <div class="hub-current-meta">
              <span>{{ activeStyleName }}</span>
              <span>{{ activeReadingName }}</span>
              <span>{{ draft.characters.length }} 位角色</span>
              <span>{{ filledPanels }} / {{ draft.panels.length }} 格已填写</span>
            </div>
          </div>
          <div class="hub-current-actions">
            <button type="button" class="wb-button primary" @click="emit('navigate', 'storyboard')">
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

      <!-- Group 1: Create -->
      <section class="hub-section" aria-labelledby="hub-create-heading">
        <div class="hub-section-head">
          <div>
            <h2 id="hub-create-heading">创作</h2>
            <p>开始新的短篇漫画、编排分镜或导出成片。</p>
          </div>
        </div>
        <div class="hub-bento-grid">
          <button
            v-for="card in createCards"
            :key="card.id"
            type="button"
            class="hub-bento-card"
            @click="card.action()"
          >
            <span class="hub-card-badge" :class="`tone-${card.tone}`">
              <Icon :name="card.icon" :size="18" />
            </span>
            <span class="hub-card-copy">
              <strong>{{ card.title }}</strong>
              <span>{{ card.desc }}</span>
            </span>
          </button>
        </div>
      </section>

      <!-- Group 2: Library -->
      <section class="hub-section" aria-labelledby="hub-library-heading">
        <div class="hub-section-head">
          <div>
            <h2 id="hub-library-heading">资产库</h2>
            <p>管理角色多视角参考、场景道具与画风配置。</p>
          </div>
        </div>
        <div class="hub-bento-grid">
          <button
            v-for="card in libraryCards"
            :key="card.id"
            type="button"
            class="hub-bento-card"
            @click="card.action()"
          >
            <span class="hub-card-badge" :class="`tone-${card.tone}`">
              <Icon :name="card.icon" :size="18" />
            </span>
            <span class="hub-card-copy">
              <strong>{{ card.title }}</strong>
              <span>{{ card.desc }}</span>
            </span>
          </button>
        </div>
      </section>

      <!-- Group 3: Style Showcase Quick-Start -->
      <section class="hub-section" aria-labelledby="hub-styles-heading">
        <div class="hub-section-head">
          <div>
            <h2 id="hub-styles-heading">四种画风预设</h2>
            <p>点选任意画风，直接套用到当前作品开始构思。</p>
          </div>
        </div>
        <div class="hub-style-grid">
          <button
            v-for="style in styleTemplates"
            :key="style.id"
            type="button"
            class="hub-style-card"
            :class="{ active: draft.stylePreset === style.id }"
            @click="emit('applyStyle', { stylePreset: style.id, readingPreset: style.reading })"
          >
            <div class="hub-style-thumb">
              <img :src="style.image" :alt="style.name" loading="lazy" decoding="async">
              <span class="hub-style-tag">{{ style.tag }}</span>
            </div>
            <div class="hub-style-meta">
              <strong>{{ style.name }}</strong>
              <Icon name="arrowUpRight" :size="15" />
            </div>
          </button>
        </div>
      </section>

      <!-- Group 4: Support & Resources -->
      <section class="hub-section" aria-labelledby="hub-support-heading">
        <div class="hub-section-head">
          <div>
            <h2 id="hub-support-heading">支持与工具</h2>
            <p>新手指南、草稿备份与账号管理。</p>
          </div>
        </div>
        <div class="hub-bento-grid">
          <button
            v-for="card in supportCards"
            :key="card.id"
            type="button"
            class="hub-bento-card"
            @click="card.action()"
          >
            <span class="hub-card-badge" :class="`tone-${card.tone}`">
              <Icon :name="card.icon" :size="18" />
            </span>
            <span class="hub-card-copy">
              <strong>{{ card.title }}</strong>
              <span>{{ card.desc }}</span>
            </span>
          </button>
        </div>
      </section>
    </div>
  </div>
</template>
