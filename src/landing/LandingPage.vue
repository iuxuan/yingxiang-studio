<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import {
  ArrowRight,
  ArrowUpRight,
  Check,
  ChevronDown,
  Menu,
  Sparkles,
  X,
} from '@lucide/vue';
import AccountMenu from '../auth/AccountMenu.vue';
import { useAuth } from '../auth/context.ts';
import type { Step, StylePreset } from '../comic/draft.ts';
import type { ReadingPreset } from '../comic/reading.ts';
import type { StudioLaunchSeed } from './handoff.ts';
import {
  faqItems,
  galleryRowA,
  galleryRowB,
  heroWallColumns,
  promptPresets,
  studioFrameTabs,
  styleShowcases,
  type GalleryCard,
} from './showcaseData.ts';
import './landing.css';

const emit = defineEmits<{
  'enter-studio': [seed?: StudioLaunchSeed];
}>();

const auth = useAuth();
const accountMenu = ref<InstanceType<typeof AccountMenu> | null>(null);
const rootEl = ref<HTMLElement | null>(null);
const lightboxDialog = ref<HTMLDialogElement | null>(null);

// Sticky navbar scroll threshold
const scrolled = ref(false);
const mobileMenuOpen = ref(false);

// Interactive Hero 3D parallax
const heroTilt = ref({ x: 0, y: 0 });
function onHeroMove(event: MouseEvent) {
  const el = event.currentTarget as HTMLElement | null;
  if (!el) return;
  const rect = el.getBoundingClientRect();
  const nx = (event.clientX - rect.left) / rect.width - 0.5;
  const ny = (event.clientY - rect.top) / rect.height - 0.5;
  heroTilt.value = { x: -ny * 9, y: nx * 11 };
}
function onHeroLeave() {
  heroTilt.value = { x: 0, y: 0 };
}
const heroStageTransform = computed(() =>
  `rotateX(${heroTilt.value.x.toFixed(2)}deg) rotateY(${heroTilt.value.y.toFixed(2)}deg)`,
);

// Section 2: Interactive Story Prompt Sandbox
const activePresetId = ref(promptPresets[0]!.id);
const sandboxPrompt = ref(promptPresets[0]!.prompt);
const sandboxStyle = ref<StylePreset>(promptPresets[0]!.stylePreset);
const sandboxReading = ref<ReadingPreset>(promptPresets[0]!.readingPreset);

const sandboxStyleMeta = computed(
  () => styleShowcases.find(s => s.id === sandboxStyle.value) ?? styleShowcases[0]!,
);

function selectPromptPreset(presetId: string) {
  const found = promptPresets.find(p => p.id === presetId);
  if (!found) return;
  activePresetId.value = found.id;
  sandboxPrompt.value = found.prompt;
  sandboxStyle.value = found.stylePreset;
  sandboxReading.value = found.readingPreset;
}

function launchFromSandbox() {
  emit('enter-studio', {
    storyBrief: sandboxPrompt.value.trim(),
    stylePreset: sandboxStyle.value,
    readingPreset: sandboxReading.value,
    step: 'story',
  });
}

// Section 3: Micro-interactive workflow demo states
const stepView = ref<'FRONT' | 'LEFT' | 'BACK' | 'RIGHT'>('FRONT');
const stepViews: { id: 'FRONT' | 'LEFT' | 'BACK' | 'RIGHT'; label: string }[] = [
  { id: 'FRONT', label: '正面' },
  { id: 'LEFT', label: '左侧' },
  { id: 'BACK', label: '背面' },
  { id: 'RIGHT', label: '右侧' },
];

// Section 4: Studio browser showcase tabs
const activeStudioTabId = ref(studioFrameTabs[0]!.id);
const activeStudioTab = computed(
  () => studioFrameTabs.find(t => t.id === activeStudioTabId.value) ?? studioFrameTabs[0]!,
);

// Section 5: Interactive 4-Style Live Showcase (auto-cycles unless paused by hover/click)
const activeStyleIdx = ref(0);
const activeStylePageIdx = ref(0);
const stylePaused = ref(false);
const activeStyle = computed(() => styleShowcases[activeStyleIdx.value] ?? styleShowcases[0]!);
const activeStylePage = computed(
  () => activeStyle.value.pages[activeStylePageIdx.value] ?? activeStyle.value.pages[0]!,
);

function chooseStyle(index: number) {
  activeStyleIdx.value = index;
  activeStylePageIdx.value = 0;
}

// Section 6: Split interactive micro-demos
const consistencyMode = ref<'orig' | 'knit' | 'front' | 'left' | 'back'>('orig');
const consistencyViews: Record<typeof consistencyMode.value, { label: string; src: string; note: string }> = {
  orig: { label: '原服装 · 正面', src: '/assets/showcase/outfit-orig.jpg', note: '同一角色版本 · 黑白西装与短裙实测输出' },
  knit: { label: '一键换装 · 针织衫', src: '/assets/showcase/outfit-knit.jpg', note: '仅改服装文案 · 黑银渐变长发与月牙发夹保持一致' },
  front: { label: '正面镜头', src: '/assets/showcase/view-front.jpg', note: '正面输入脸部 + 正面图 · 银杏道开场镜头' },
  left: { label: '左侧近景', src: '/assets/showcase/view-left.jpg', note: '侧面自动切换单图参考 · 单眼侧面轮廓清晰' },
  back: { label: '背影行走', src: '/assets/showcase/view-back.jpg', note: '背面切换背面单图 · 避免后腰多出多余道具' },
};

const propMode = ref<'visible' | 'occluded'>('visible');
const propViews = {
  visible: {
    label: '相机 VISIBLE（可见）',
    src: '/assets/showcase/prop-visible.jpg',
    note: '同时发送「摄影社银杏道」与「银黑复古相机」锚定图，锁定银黑机身造型。',
  },
  occluded: {
    label: '相机 OCCLUDED（遮挡）',
    src: '/assets/showcase/prop-occluded.jpg',
    note: '背影镜将相机标记为遮挡：保留设定快照但不发送相机图，避免画到人物背后。',
  },
};

const liveDialogueText = ref('你在这儿绕了两圈。要进来看看吗？');
const sampleDialogueChips = [
  '你在这儿绕了两圈。要进来看看吗？',
  '就在这儿，日落的光正好。',
  '再晚一点，光就跑了。',
];

// Section 7: Lightbox
const lightboxCard = ref<{ title: string; src: string; caption: string; stylePreset: StylePreset; readingPreset: ReadingPreset } | null>(null);
function openLightbox(card: GalleryCard) {
  lightboxCard.value = {
    title: card.title,
    src: card.src,
    caption: `${card.styleName} · ${card.tag}（真实方舟生成成品）`,
    stylePreset: card.stylePreset,
    readingPreset: card.readingPreset,
  };
  lightboxDialog.value?.showModal();
}
function openStyleLightbox() {
  lightboxCard.value = {
    title: `${activeStyle.value.name} · ${activeStylePage.value.label}`,
    src: activeStylePage.value.src,
    caption: activeStylePage.value.caption,
    stylePreset: activeStyle.value.id,
    readingPreset: activeStyle.value.readingPreset,
  };
  lightboxDialog.value?.showModal();
}
function closeLightbox() {
  lightboxDialog.value?.close();
}

// Section 8: FAQ Accordion
const openFaqIdx = ref<number | null>(0);
function toggleFaq(index: number) {
  openFaqIdx.value = openFaqIdx.value === index ? null : index;
}

function goStudio(step: Step = 'characters') {
  mobileMenuOpen.value = false;
  emit('enter-studio', { step });
}

function openAuthDialog() {
  mobileMenuOpen.value = false;
  accountMenu.value?.open();
}

function scrollToSection(id: string) {
  mobileMenuOpen.value = false;
  const target = document.getElementById(id);
  if (target) {
    target.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }
}

let observer: IntersectionObserver | null = null;
let styleTimer: ReturnType<typeof setInterval> | null = null;

function onScroll() {
  scrolled.value = window.scrollY > 36;
}

onMounted(() => {
  onScroll();
  window.addEventListener('scroll', onScroll, { passive: true });

  if (typeof IntersectionObserver !== 'undefined' && rootEl.value) {
    observer = new IntersectionObserver(
      entries => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            entry.target.classList.add('is-visible');
            observer?.unobserve(entry.target);
          }
        }
      },
      { threshold: 0.04, rootMargin: '0px 0px 40px 0px' },
    );
    rootEl.value.querySelectorAll('.lp-reveal').forEach(node => observer?.observe(node));
  } else {
    rootEl.value?.querySelectorAll('.lp-reveal').forEach(node => node.classList.add('is-visible'));
  }

  styleTimer = setInterval(() => {
    if (!stylePaused.value) {
      activeStyleIdx.value = (activeStyleIdx.value + 1) % styleShowcases.length;
      activeStylePageIdx.value = 0;
    }
  }, 6500);
});

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll);
  observer?.disconnect();
  if (styleTimer) clearInterval(styleTimer);
});
</script>

<template>
  <div ref="rootEl" class="lp-root">
    <!-- 0. Sticky Smart Navigation -->
    <header class="lp-nav" :class="{ 'is-scrolled': scrolled, 'is-menu-open': mobileMenuOpen }">
      <div class="lp-container lp-nav-inner">
        <a href="#top" class="lp-brand" @click.prevent="scrollToSection('top')">
          <img src="/assets/brand/cat-muse-logo.png" alt="映想漫画 Logo">
          <span>映想漫画<small>YINGXIANG COMICS</small></span>
        </a>

        <nav class="lp-nav-links" aria-label="首页导航">
          <a href="#workflow" @click.prevent="scrollToSection('workflow')">创作流程</a>
          <a href="#studio" @click.prevent="scrollToSection('studio')">工作台</a>
          <a href="#styles" @click.prevent="scrollToSection('styles')">四大画风</a>
          <a href="#features" @click.prevent="scrollToSection('features')">核心能力</a>
          <a href="#gallery" @click.prevent="scrollToSection('gallery')">真实样片</a>
          <a href="#faq" @click.prevent="scrollToSection('faq')">常见问题</a>
        </nav>

        <div class="lp-nav-actions">
          <button
            v-if="!auth.state.user"
            type="button"
            class="lp-nav-login"
            @click="openAuthDialog"
          >
            登录
          </button>
          <button
            v-else
            type="button"
            class="lp-nav-login"
            @click="openAuthDialog"
          >
            {{ auth.state.user.username }}
          </button>
          <button type="button" class="lp-btn lp-btn-primary lp-nav-cta" @click="goStudio('characters')">
            <span>{{ auth.state.user ? '进入工作台' : '开始创作' }}</span>
            <ArrowRight :size="15" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
          </button>
          <button
            type="button"
            class="lp-nav-menu-btn"
            :aria-expanded="mobileMenuOpen"
            aria-label="打开导航菜单"
            @click="mobileMenuOpen = !mobileMenuOpen"
          >
            <X v-if="mobileMenuOpen" :size="20" :stroke-width="2" aria-hidden="true" />
            <Menu v-else :size="20" :stroke-width="2" aria-hidden="true" />
          </button>
        </div>
      </div>
    </header>

    <!-- Mobile Navigation Drawer & Backdrop -->
    <Transition name="lp-backdrop">
      <div
        v-if="mobileMenuOpen"
        class="lp-mobile-backdrop"
        aria-hidden="true"
        @click="mobileMenuOpen = false"
      />
    </Transition>
    <Transition name="lp-drawer">
      <div v-if="mobileMenuOpen" class="lp-mobile-drawer">
        <a href="#workflow" @click.prevent="scrollToSection('workflow')">创作流程</a>
        <a href="#studio" @click.prevent="scrollToSection('studio')">一站式工作台</a>
        <a href="#styles" @click.prevent="scrollToSection('styles')">四大代表画风</a>
        <a href="#features" @click.prevent="scrollToSection('features')">角色锚定与对白</a>
        <a href="#gallery" @click.prevent="scrollToSection('gallery')">真实生成样片</a>
        <a href="#faq" @click.prevent="scrollToSection('faq')">常见问题</a>
        <div class="lp-mobile-drawer-actions">
          <button type="button" class="lp-btn lp-btn-glass" @click="openAuthDialog">
            {{ auth.state.user ? auth.state.user.username : '账号登录' }}
          </button>
          <button type="button" class="lp-btn lp-btn-primary" @click="goStudio('characters')">
            <span>进入工作台</span>
            <ArrowRight :size="16" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
          </button>
        </div>
      </div>
    </Transition>

    <!-- Hidden AccountMenu instance providing the real hardened auth modal -->
    <div class="lp-hidden-account-trigger">
      <AccountMenu ref="accountMenu" :has-unsaved-changes="false" />
    </div>

    <!-- 1. Full-Bleed Dark Perspective Hero -->
    <section id="top" class="lp-hero" @mousemove="onHeroMove" @mouseleave="onHeroLeave">
      <div class="lp-hero-backdrop" aria-hidden="true">
        <div class="lp-hero-wall">
          <div
            v-for="(col, colIdx) in heroWallColumns"
            :key="colIdx"
            class="lp-wall-col"
            :class="`dir-${col.direction}`"
            :style="{ '--wall-dur': col.duration }"
          >
            <div v-for="dup in 2" :key="dup" class="lp-wall-track">
              <div v-for="(tile, tIdx) in col.tiles" :key="`${dup}-${tIdx}`" class="lp-wall-tile">
                <img :src="tile" alt="" decoding="async">
              </div>
            </div>
          </div>
        </div>
      </div>
      <div class="lp-hero-scrim" aria-hidden="true" />

      <div class="lp-container lp-hero-grid">
        <div class="lp-hero-copy">
          <div class="lp-hero-badge">
            <span class="lp-pulse-dot" aria-hidden="true" />
            <span>角色四视图锚定 · 八格连载全链路上线</span>
          </div>

          <h1>
            让每个人成为<br>
            <span class="lp-gradient-text">自己漫画的主角</span>
          </h1>

          <p class="lp-hero-subtitle">
            写下故事梗概、锁定角色正侧背四视图与关键道具，逐格生成并对照采用。独立画外对白层改字不重绘，支持国漫、韩漫、日漫与 3D 四大画风及高清 PNG / 多页 PDF 一键导出。
          </p>

          <div class="lp-hero-ctas">
            <button type="button" class="lp-btn lp-btn-primary lp-btn-lg" @click="goStudio('story')">
              <span>开始创作你的第一话</span>
              <ArrowRight :size="17" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
            </button>
            <button type="button" class="lp-btn lp-btn-glass lp-btn-lg" @click="scrollToSection('styles')">
              <span>浏览真实生成样片</span>
            </button>
          </div>

          <div class="lp-hero-stats" aria-label="核心能力一览">
            <div class="lp-hero-stat">
              <strong>4 大画风</strong>
              <span>国漫 · 韩漫 · 日漫 · 3D</span>
            </div>
            <div class="lp-hero-stat">
              <strong>3 种版式</strong>
              <span>长条 · 左→右 · 右→左</span>
            </div>
            <div class="lp-hero-stat">
              <strong>全链路导出</strong>
              <span>PNG · 多页 PDF · ZIP</span>
            </div>
          </div>
        </div>

        <!-- Right Interactive 3D Parallax Staggered Manga Panels -->
        <div class="lp-hero-stage" aria-hidden="true">
          <div class="lp-hero-stage-inner" :style="{ transform: heroStageTransform }">
            <div class="lp-hero-chip">
              <img src="/assets/comic/zhixia-3d-face.png" alt="">
              <span>沈知夏 · 四视图锚定已锁定</span>
            </div>

            <div class="lp-manga-card lp-manga-card-a">
              <img src="/assets/showcase/jp-page-1.jpg" alt="日漫黑白网点实测样片">
              <span class="lp-comic-bubble lp-bubble-a">「你在这儿绕了两圈？」</span>
            </div>

            <div class="lp-manga-card lp-manga-card-b">
              <img src="/assets/showcase/view-front.jpg" alt="银杏道角色锚定真实输出">
              <span class="lp-comic-bubble lp-bubble-b">「再晚一点，光就跑了。」</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Sculptural Curved Wave into Light Canvas -->
      <div class="lp-hero-wave" aria-hidden="true">
        <svg viewBox="0 0 1440 72" preserveAspectRatio="none">
          <path fill="#ffffff" d="M0,48 C360,92 1080,4 1440,52 L1440,72 L0,72 Z" />
        </svg>
      </div>
    </section>

    <!-- 2. Interactive "Try-It-Now" Story Prompt Sandbox -->
    <section class="lp-sandbox-section" aria-label="快速体验故事构思">
      <div class="lp-container lp-sandbox-wrap lp-reveal">
        <div class="lp-sandbox-top">
          <span class="lp-sandbox-label"><Sparkles :size="14" :stroke-width="2.2" class="lp-inline-icon" aria-hidden="true" />即刻构思你的第一话</span>
          <div class="lp-preset-pills" role="group" aria-label="故事灵感模板">
            <button
              v-for="preset in promptPresets"
              :key="preset.id"
              type="button"
              class="lp-preset-pill"
              :class="{ active: activePresetId === preset.id }"
              @click="selectPromptPreset(preset.id)"
            >
              {{ preset.label }}
            </button>
          </div>
        </div>

        <div class="lp-sandbox-card">
          <div class="lp-sandbox-input-row">
            <textarea
              v-model="sandboxPrompt"
              class="lp-sandbox-textarea"
              rows="3"
              aria-label="输入故事梗概"
              placeholder="输入你想画的故事场景、人物关系与转折，直接带入工作台生成八格分镜…"
              @input="activePresetId = ''"
            />
            <div class="lp-sandbox-avatars" title="预置原创主角：沈知夏 & 林川">
              <img class="lp-sandbox-avatar" src="/assets/comic/zhixia-3d-face.png" alt="沈知夏">
              <img class="lp-sandbox-avatar" src="/assets/comic/zhixia-anchor-face.jpg" alt="角色参考">
            </div>
          </div>

          <div class="lp-sandbox-toolbar">
            <div class="lp-sandbox-controls">
              <label class="lp-select-chip">
                <img :src="sandboxStyleMeta.cardImage" alt="">
                <span class="lp-select-meta">
                  <span>画风预设</span>
                  <select v-model="sandboxStyle" aria-label="选择画风预设">
                    <option v-for="s in styleShowcases" :key="s.id" :value="s.id">
                      {{ s.name }}
                    </option>
                  </select>
                </span>
              </label>

              <label class="lp-select-chip">
                <span class="lp-select-meta" style="padding-left: 6px;">
                  <span>阅读版式</span>
                  <select v-model="sandboxReading" aria-label="选择阅读版式">
                    <option value="CN_PAGE">国漫彩页（左→右）</option>
                    <option value="KR_STRIP">韩漫长条（竖屏滑动）</option>
                    <option value="JP_PAGE">日漫页漫（右→左 R2L）</option>
                  </select>
                </span>
              </label>
            </div>

            <button type="button" class="lp-btn lp-btn-primary" @click="launchFromSandbox">
              <Sparkles :size="15" :stroke-width="2.2" aria-hidden="true" />
              <span>带入工作台生成分镜</span>
              <ArrowRight :size="16" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- 3. 3-Step Animated Workflow Cards -->
    <section id="workflow" class="lp-section">
      <div class="lp-container">
        <div class="lp-section-head lp-reveal">
          <span class="lp-eyebrow">三步完成一部短篇漫画</span>
          <h2>不会画画，也能掌控每一格镜头</h2>
          <p>把角色造型、分镜叙事与气泡排版拆成清晰可控的三步，每一步都能随时修改、局部重绘与恢复上一张。</p>
        </div>

        <div class="lp-steps-grid">
          <!-- Step 1 -->
          <article class="lp-step-card lp-reveal" style="--reveal-delay: 0ms;">
            <div class="lp-step-head">
              <div class="lp-step-num">01</div>
              <div>
                <span>STEP 1</span>
                <h3>锁定角色四视图</h3>
              </div>
            </div>
            <div class="lp-step-visual">
              <img class="lp-step-turnaround" src="/assets/comic/zhixia-3d-turnaround.png" alt="角色四视图参考" loading="lazy">
              <div class="lp-step-chips" role="group" aria-label="视角预览">
                <button
                  v-for="v in stepViews"
                  :key="v.id"
                  type="button"
                  class="lp-step-chip"
                  :class="{ active: stepView === v.id }"
                  @click="stepView = v.id"
                >
                  {{ v.label }}
                </button>
              </div>
            </div>
            <p class="lp-step-desc">上传脸部与正/左/背/右独立参考并确认版本，每格按镜头方向精准选图，换装也能认出同一张脸。</p>
            <svg class="lp-step-arrow" viewBox="0 0 36 36" fill="none" aria-hidden="true">
              <path d="M4 18 C14 8, 22 28, 31 18" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" />
              <path d="M26 13 L32 18 L26 23" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </article>

          <!-- Step 2 -->
          <article class="lp-step-card lp-reveal" style="--reveal-delay: 110ms;">
            <div class="lp-step-head">
              <div class="lp-step-num">02</div>
              <div>
                <span>STEP 2</span>
                <h3>编排八格分镜并逐格出图</h3>
              </div>
            </div>
            <div class="lp-step-visual">
              <div class="lp-mini-grid-8">
                <div v-for="n in 8" :key="n" class="lp-mini-cell" :class="{ lit: n <= 4 }">
                  0{{ n }}
                </div>
              </div>
              <div class="lp-mini-prompt-bar">
                <span>AI 规划八格 + 异步排队绘制</span>
                <span class="lp-mini-prompt-pill">单格重绘</span>
              </div>
            </div>
            <p class="lp-step-desc">输入梗概一键生成结构化八格脚本，支持场景与道具跨格复用、候选并排对照与一键恢复上一张。</p>
            <svg class="lp-step-arrow" viewBox="0 0 36 36" fill="none" aria-hidden="true">
              <path d="M4 18 C14 28, 22 8, 31 18" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" />
              <path d="M26 13 L32 18 L26 23" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </article>

          <!-- Step 3 -->
          <article class="lp-step-card lp-reveal" style="--reveal-delay: 220ms;">
            <div class="lp-step-head">
              <div class="lp-step-num">03</div>
              <div>
                <span>STEP 3</span>
                <h3>排版对白与高清导出</h3>
              </div>
            </div>
            <div class="lp-step-visual">
              <div class="lp-step-export-preview">
                <img src="/assets/showcase/cn-page-1.jpg" alt="国漫成品导出预览" loading="lazy">
              </div>
              <div class="lp-step-export-tags">
                <span>长条 PNG</span>
                <span>L2R / R2L PDF</span>
                <span>ZIP 备份包</span>
              </div>
            </div>
            <p class="lp-step-desc">独立画外对白层随时改字不触发重绘，沉浸式阅读三种版式，一键导出高清 PNG、多页 PDF 与完整项目备份。</p>
          </article>
        </div>
      </div>
    </section>

    <!-- 4. Full-Featured Studio Showcase (Interactive Browser Window Mockup) -->
    <section id="studio" class="lp-section lp-band-muted">
      <div class="lp-container">
        <div class="lp-section-head lp-reveal">
          <span class="lp-eyebrow">全功能一站式工作台</span>
          <h2>从角色卡到成品导出，全在同一个创作空间</h2>
          <p>无需切来切去拼图排版。角色参考版本、场景道具锚定、任务进度队列与多版式阅读器开箱即用。</p>
        </div>

        <div class="lp-browser-tabs lp-reveal" role="tablist" aria-label="工作台界面切换">
          <button
            v-for="tab in studioFrameTabs"
            :key="tab.id"
            type="button"
            role="tab"
            :aria-selected="activeStudioTabId === tab.id"
            class="lp-browser-tab"
            :class="{ active: activeStudioTabId === tab.id }"
            @click="activeStudioTabId = tab.id"
          >
            {{ tab.label }}
          </button>
        </div>

        <div class="lp-browser-frame lp-reveal">
          <div class="lp-browser-chrome">
            <div class="lp-browser-dots" aria-hidden="true"><i /><i /><i /></div>
            <div class="lp-browser-url">yingxiang-studio · #comic/{{ activeStudioTab.step }}</div>
            <span style="width: 48px;" aria-hidden="true" />
          </div>
          <div class="lp-browser-viewport" @click="goStudio(activeStudioTab.step)">
            <img
              v-for="tab in studioFrameTabs"
              :key="tab.id"
              :src="tab.src"
              :alt="tab.label"
              :class="{ 'is-active': activeStudioTabId === tab.id }"
              loading="lazy"
              decoding="async"
            >
            <div class="lp-browser-overlay">
              <p>{{ activeStudioTab.subtitle }}</p>
              <button
                type="button"
                class="lp-btn lp-btn-primary"
                @click.stop="goStudio(activeStudioTab.step)"
              >
                <span>打开此模块</span>
                <ArrowRight :size="16" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 5. Interactive Tabbed 4-Style Live Showcase (Anifusion Sec 9 Asymmetric Grid) -->
    <section id="styles" class="lp-section">
      <div class="lp-container">
        <div class="lp-section-head lp-reveal">
          <span class="lp-eyebrow">四套真实八格实测画风</span>
          <h2>同一套剧本，一键切换四大漫画表现力</h2>
          <p>下方全部样片均由火山方舟 Seedream 真实生成并导出，点击右侧卡片可实时切换预览不同画风与分页效果。</p>
        </div>

        <div
          class="lp-style-layout lp-reveal"
          @mouseenter="stylePaused = true"
          @mouseleave="stylePaused = false"
        >
          <!-- Left: Big Stage -->
          <div class="lp-style-stage">
            <div class="lp-style-stage-media">
              <Transition name="lp-fade" mode="out-in">
                <img
                  :key="activeStylePage.src"
                  :src="activeStylePage.src"
                  :alt="activeStylePage.caption"
                  loading="lazy"
                  decoding="async"
                  @click="openStyleLightbox"
                >
              </Transition>

              <div class="lp-style-page-pills" role="group" aria-label="样片页码切换">
                <button
                  v-for="(page, pIdx) in activeStyle.pages"
                  :key="page.label"
                  type="button"
                  :class="{ active: activeStylePageIdx === pIdx }"
                  @click="activeStylePageIdx = pIdx"
                >
                  {{ page.label }}
                </button>
              </div>
            </div>

            <div class="lp-style-stage-footer">
              <div>
                <strong style="font-size: 16px; display: block;">{{ activeStyle.name }}</strong>
                <span style="font-size: 13px; color: var(--lp-muted);">{{ activeStylePage.caption }}</span>
              </div>
              <button
                type="button"
                class="lp-btn lp-btn-outline"
                @click="emit('enter-studio', { stylePreset: activeStyle.id, readingPreset: activeStyle.readingPreset, step: 'story' })"
              >
                <span>用此画风创作</span>
                <ArrowRight :size="15" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>

            <div class="lp-style-specs">
              <span v-for="spec in activeStyle.specs" :key="spec">{{ spec }}</span>
            </div>
          </div>

          <!-- Right: 2x2 Dark-Scrimmed Interactive Selector Cards -->
          <div class="lp-style-cards">
            <button
              v-for="(item, idx) in styleShowcases"
              :key="item.id"
              type="button"
              class="lp-style-card"
              :class="{ active: activeStyleIdx === idx }"
              @click="chooseStyle(idx)"
            >
              <img :src="item.cardImage" :alt="item.name" loading="lazy" decoding="async">
              <div class="lp-style-card-content">
                <span class="lp-style-card-badge">{{ item.badge }}</span>
                <h3>{{ item.name }}</h3>
                <p>{{ item.tagline }}</p>
              </div>
              <div v-if="activeStyleIdx === idx && !stylePaused" class="lp-style-progress" aria-hidden="true">
                <i :key="activeStyleIdx" />
              </div>
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- 6. Alternating Interactive Split Features (Z-Pattern Cadence) -->
    <section id="features" class="lp-section lp-band-muted">
      <div class="lp-container">
        <!-- Row 1: Character Consistency & Outfit Swap -->
        <div class="lp-split lp-reveal">
          <div class="lp-split-copy">
            <span class="lp-eyebrow">人物一致性锚定</span>
            <h2>正面、侧面、背影与换装，<br>依然是你的同一位主角</h2>
            <p>确认角色版本后，服务端根据分镜方向自动发送正面组合图或侧/背单视角图；需要换服装时只替换本格着装描述，不丢脸型与辨识特征。</p>
            <ul>
              <li><span class="lp-check-badge" aria-hidden="true"><Check :size="13" :stroke-width="2.6" /></span> 不可变角色版本快照，历史生成可追溯</li>
              <li><span class="lp-check-badge" aria-hidden="true"><Check :size="13" :stroke-width="2.6" /></span> 四视图单视角匹配，避免侧背面强行拉回正脸</li>
              <li><span class="lp-check-badge" aria-hidden="true"><Check :size="13" :stroke-width="2.6" /></span> 同一主角单格自由换装，保留发色与配饰</li>
            </ul>
            <button type="button" class="lp-btn lp-btn-primary" @click="goStudio('characters')">
              <span>去配置角色参考</span>
              <ArrowRight :size="16" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
            </button>
          </div>

          <div class="lp-demo-card">
            <div class="lp-demo-pills" role="group" aria-label="切换角色实测对比">
              <button
                v-for="(val, key) in consistencyViews"
                :key="key"
                type="button"
                class="lp-demo-pill accent"
                :class="{ active: consistencyMode === key }"
                @click="consistencyMode = key"
              >
                {{ val.label }}
              </button>
            </div>
            <div class="lp-demo-stage">
              <Transition name="lp-fade" mode="out-in">
                <img
                  :key="consistencyMode"
                  :src="consistencyViews[consistencyMode].src"
                  :alt="consistencyViews[consistencyMode].label"
                  loading="lazy"
                  decoding="async"
                >
              </Transition>
            </div>
            <div class="lp-demo-caption">
              <span>{{ consistencyViews[consistencyMode].note }}</span>
              <strong>真实 API 输出</strong>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="lp-section">
      <div class="lp-container">
        <!-- Row 2 (Reversed): Scene & Prop Anchoring -->
        <div class="lp-split is-reversed lp-reveal">
          <div class="lp-split-copy">
            <span class="lp-eyebrow">场景与道具跨格复用</span>
            <h2>关键道具稳住外形，<br>遮挡与可见逐格精准可控</h2>
            <p>把银杏道场景、复古相机等核心道具登记为项目锚定资产。每格自由勾选可见（VISIBLE）或遮挡（OCCLUDED），被遮挡道具只保留记录不发给模型，防止背影镜头画穿帮。</p>
            <ul>
              <li><span class="lp-check-badge" aria-hidden="true"><Check :size="13" :stroke-width="2.6" /></span> 每格最多绑定 3 项场景/道具参考</li>
              <li><span class="lp-check-badge" aria-hidden="true"><Check :size="13" :stroke-width="2.6" /></span> 显式遮挡开关，解决背影误画胸前道具</li>
              <li><span class="lp-check-badge" aria-hidden="true"><Check :size="13" :stroke-width="2.6" /></span> 采用图自动留存生成当时的参考快照</li>
            </ul>
            <button type="button" class="lp-btn lp-btn-outline" @click="goStudio('storyboard')">
              <span>查看分镜锚定控制</span>
              <ArrowRight :size="15" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
            </button>
          </div>

          <div class="lp-demo-card">
            <div class="lp-demo-pills" role="group" aria-label="切换道具可见状态">
              <button
                type="button"
                class="lp-demo-pill accent"
                :class="{ active: propMode === 'visible' }"
                @click="propMode = 'visible'"
              >
                {{ propViews.visible.label }}
              </button>
              <button
                type="button"
                class="lp-demo-pill"
                :class="{ active: propMode === 'occluded' }"
                @click="propMode = 'occluded'"
              >
                {{ propViews.occluded.label }}
              </button>
            </div>
            <div class="lp-demo-stage">
              <Transition name="lp-fade" mode="out-in">
                <img
                  :key="propMode"
                  :src="propViews[propMode].src"
                  :alt="propViews[propMode].label"
                  loading="lazy"
                  decoding="async"
                >
              </Transition>
            </div>
            <div class="lp-demo-caption">
              <span>{{ propViews[propMode].note }}</span>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="lp-section lp-band-muted">
      <div class="lp-container">
        <!-- Row 3: Live External Dialogue & Export -->
        <div class="lp-split lp-reveal">
          <div class="lp-split-copy">
            <span class="lp-eyebrow">独立文字层 · 零乱码导出</span>
            <h2>改对白不重绘画面，<br>高清 PNG 与多页 PDF 一键成片</h2>
            <p>不赌模型把中文画对。台词、旁白与音效由应用独立排版在画外下方，下方输入框可直接试改台词，感受零等待、零扣费的实时排版。</p>
            <ul>
              <li><span class="lp-check-badge" aria-hidden="true"><Check :size="13" :stroke-width="2.6" /></span> 随时修改台词、说话人与气泡顺序，不发起生图请求</li>
              <li><span class="lp-check-badge" aria-hidden="true"><Check :size="13" :stroke-width="2.6" /></span> 浏览器零依赖导出高清长条/分页 PNG 与 L2R/R2L 多页 PDF</li>
              <li><span class="lp-check-badge" aria-hidden="true"><Check :size="13" :stroke-width="2.6" /></span> 完整 .zip 备份包一键迁移全部图片与草稿</li>
            </ul>
            <button type="button" class="lp-btn lp-btn-primary" @click="goStudio('reader')">
              <span>体验沉浸阅读与导出</span>
              <ArrowRight :size="16" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
            </button>
          </div>

          <div class="lp-demo-card">
            <div class="lp-demo-pills" role="group" aria-label="快捷替换台词">
              <button
                v-for="line in sampleDialogueChips"
                :key="line"
                type="button"
                class="lp-demo-pill"
                :class="{ active: liveDialogueText === line }"
                @click="liveDialogueText = line"
              >
                {{ line.slice(0, 9) }}…
              </button>
            </div>
            <div class="lp-dialogue-demo-frame">
              <img src="/assets/showcase/view-front.jpg" alt="画外对白实时预览" loading="lazy">
              <div class="lp-dialogue-strip">
                <div class="lp-live-bubble">
                  <small>沈知夏 · 对白</small>
                  {{ liveDialogueText || '输入任意中文台词，实时预览画外气泡…' }}
                </div>
              </div>
            </div>
            <input
              v-model="liveDialogueText"
              class="lp-live-input"
              type="text"
              maxlength="80"
              aria-label="试改演示对白"
              placeholder="在这里直接改台词，画面保持不动…"
            >
          </div>
        </div>
      </div>
    </section>

    <!-- 7. Dual-Row Infinite Counter-Scrolling Real Gallery -->
    <section id="gallery" class="lp-section">
      <div class="lp-container">
        <div class="lp-section-head lp-reveal">
          <span class="lp-eyebrow">真实样片画廊</span>
          <h2>每一张，都是工作台真实生成的成品</h2>
          <p>悬停可暂停滚动，点击任意作品可放大查看细节，并一键套用同款画风与版式开始创作。</p>
        </div>
      </div>

      <div class="lp-marquee-stack lp-reveal">
        <!-- Row A: Leftward -->
        <div class="lp-marquee-row dir-left">
          <div v-for="dup in 2" :key="`a-${dup}`" class="lp-gallery-track">
            <button
              v-for="card in galleryRowA"
              :key="`${dup}-${card.id}`"
              type="button"
              class="lp-gallery-card"
              :class="{ wide: card.aspect === 'wide' }"
              @click="openLightbox(card)"
            >
              <div class="lp-gallery-thumb">
                <img :src="card.src" :alt="card.title" loading="lazy" decoding="async">
                <span class="lp-gallery-tag">{{ card.tag }}</span>
              </div>
              <div class="lp-gallery-meta">
                <div>
                  <strong>{{ card.title }}</strong>
                  <span>{{ card.styleName }}</span>
                </div>
                <ArrowUpRight :size="16" :stroke-width="2" class="lp-gallery-arrow" aria-hidden="true" />
              </div>
            </button>
          </div>
        </div>

        <!-- Row B: Rightward -->
        <div class="lp-marquee-row dir-right">
          <div v-for="dup in 2" :key="`b-${dup}`" class="lp-gallery-track">
            <button
              v-for="card in galleryRowB"
              :key="`${dup}-${card.id}`"
              type="button"
              class="lp-gallery-card"
              :class="{ wide: card.aspect === 'wide' }"
              @click="openLightbox(card)"
            >
              <div class="lp-gallery-thumb">
                <img :src="card.src" :alt="card.title" loading="lazy" decoding="async">
                <span class="lp-gallery-tag">{{ card.tag }}</span>
              </div>
              <div class="lp-gallery-meta">
                <div>
                  <strong>{{ card.title }}</strong>
                  <span>{{ card.styleName }}</span>
                </div>
                <ArrowUpRight :size="16" :stroke-width="2" class="lp-gallery-arrow" aria-hidden="true" />
              </div>
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- 8. Smooth Grid FAQ Accordion -->
    <section id="faq" class="lp-section lp-band-muted">
      <div class="lp-container">
        <div class="lp-section-head lp-reveal">
          <span class="lp-eyebrow">FAQ</span>
          <h2>常见问题</h2>
        </div>

        <div class="lp-faq-list lp-reveal">
          <div
            v-for="(item, idx) in faqItems"
            :key="item.q"
            class="lp-faq-item"
            :class="{ open: openFaqIdx === idx }"
          >
            <button
              type="button"
              class="lp-faq-trigger"
              :aria-expanded="openFaqIdx === idx"
              @click="toggleFaq(idx)"
            >
              <span>{{ item.q }}</span>
              <span class="lp-faq-chevron" aria-hidden="true">
                <ChevronDown :size="15" :stroke-width="2.2" />
              </span>
            </button>
            <div class="lp-faq-body">
              <div>
                <p>{{ item.a }}</p>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 9. Dark Kinetic Final CTA Banner -->
    <section class="lp-cta-band">
      <div class="lp-container lp-cta-inner lp-reveal">
        <h2>准备好画出你的第一话了吗？</h2>
        <p>无需绘画基础。先在访客空间免费编排角色与分镜，登录后可云端保存项目并一键调用真实画风生成。</p>
        <div class="lp-cta-actions">
          <button type="button" class="lp-btn lp-btn-primary lp-btn-lg" @click="goStudio('story')">
            <span>立即进入创作工作台</span>
            <ArrowRight :size="17" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
          </button>
          <button type="button" class="lp-btn lp-btn-glass lp-btn-lg" @click="goStudio('reader')">
            <span>直接试读 8 格样片</span>
          </button>
        </div>
      </div>
    </section>

    <!-- Footer -->
    <footer class="lp-footer">
      <div class="lp-container">
        <div class="lp-footer-grid">
          <div class="lp-footer-brand">
            <a href="#top" class="lp-brand" @click.prevent="scrollToSection('top')">
              <img src="/assets/brand/cat-muse-logo.png" alt="映想漫画 Logo">
              <span>映想漫画<small>YINGXIANG COMICS</small></span>
            </a>
            <p>面向普通创作者的短篇漫画工作台：角色设定、八格分镜、四视图锚定、独立对白层与高清多格式导出。</p>
          </div>

          <div class="lp-footer-links" aria-label="快捷入口">
            <button type="button" @click="goStudio('story')">01 构思与大纲</button>
            <button type="button" @click="goStudio('characters')">02 角色设定</button>
            <button type="button" @click="goStudio('storyboard')">03 分镜脚本</button>
            <button type="button" @click="goStudio('reader')">04 阅读预览</button>
            <button type="button" @click="openAuthDialog">账号登录</button>
          </div>
        </div>

        <div class="lp-footer-bottom">
          <span>映想漫画 · 让每个人成为自己漫画的主角</span>
          <span>支持国漫彩页 · 韩漫条漫 · 日漫黑白网点 · 3D 半写实</span>
        </div>
      </div>
    </footer>

    <!-- Fullscreen Artwork Lightbox -->
    <dialog ref="lightboxDialog" class="lp-lightbox" aria-label="样片放大预览" @click.self="closeLightbox">
      <template v-if="lightboxCard">
        <div class="lp-lightbox-head">
          <h3>{{ lightboxCard.title }}</h3>
          <button type="button" class="lp-lightbox-close" aria-label="关闭预览" @click="closeLightbox">
            <X :size="18" :stroke-width="2" aria-hidden="true" />
          </button>
        </div>
        <img class="lp-lightbox-img" :src="lightboxCard.src" :alt="lightboxCard.title">
        <div class="lp-lightbox-foot">
          <span>{{ lightboxCard.caption }}</span>
          <button
            type="button"
            class="lp-btn lp-btn-primary"
            @click="closeLightbox(); emit('enter-studio', { stylePreset: lightboxCard.stylePreset, readingPreset: lightboxCard.readingPreset, step: 'story' })"
          >
            <span>用同款画风开始创作</span>
            <ArrowRight :size="16" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
          </button>
        </div>
      </template>
    </dialog>
  </div>
</template>
