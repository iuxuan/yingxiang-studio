<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import {
  ArrowRight,
  Check,
  ChevronDown,
  Menu,
  MoveHorizontal,
  X,
} from '@lucide/vue';
import AccountMenu from '../auth/AccountMenu.vue';
import { useAuth } from '../auth/context.ts';
import type { Step, StylePreset } from '../comic/draft.ts';
import type { ReadingPreset } from '../comic/reading.ts';
import { useMagicBentoGrid, useMagnetHandlers, useTiltHandlers } from '../ui/motion.ts';
import type { StudioLaunchSeed } from './handoff.ts';
import {
  faqItems,
  galleryRowA,
  galleryRowB,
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
const lightboxDialog = ref<HTMLDialogElement | null>(null);
const rootEl = ref<HTMLElement | null>(null);
const workbenchSelectArea = ref<HTMLElement | null>(null);
const workbenchGridRef = ref<HTMLElement | null>(null);

const heroMainChars = Array.from('让每个人成为');
const heroAccentChars = Array.from('自己漫画的主角');

const heroSpot = ref({ x: '50%', y: '24%', active: 0 });
const closingSpot = ref({ x: '50%', y: '50%', active: 0 });

const wbBento = useMagicBentoGrid(workbenchGridRef, { proximity: 180, smoothing: 0.22 });
const { onTiltMove: onSpreadTiltMove, onTiltLeave: onSpreadTiltLeave } = useTiltHandlers({ maxTilt: 6.5, parallax: 8 });
const { onTiltMove: onCardTiltMove, onTiltLeave: onCardTiltLeave } = useTiltHandlers({ maxTilt: 5, parallax: 5 });
const { onMagnetMove, onMagnetLeave } = useMagnetHandlers(6);

function onHeroPointerMove(event: PointerEvent) {
  if (reducedMotion.value || event.pointerType === 'touch') return;
  const el = event.currentTarget as HTMLElement | null;
  if (!el) return;
  const rect = el.getBoundingClientRect();
  heroSpot.value = {
    x: `${Math.round(event.clientX - rect.left)}px`,
    y: `${Math.round(event.clientY - rect.top)}px`,
    active: 1,
  };
}
function onHeroPointerLeave() {
  heroSpot.value = { ...heroSpot.value, active: 0 };
}

function onClosingPointerMove(event: PointerEvent) {
  if (reducedMotion.value || event.pointerType === 'touch') return;
  const el = event.currentTarget as HTMLElement | null;
  if (!el) return;
  const rect = el.getBoundingClientRect();
  closingSpot.value = {
    x: `${Math.round(event.clientX - rect.left)}px`,
    y: `${Math.round(event.clientY - rect.top)}px`,
    active: 1,
  };
}
function onClosingPointerLeave() {
  closingSpot.value = { ...closingSpot.value, active: 0 };
}

const scrolled = ref(false);
const mobileMenuOpen = ref(false);
const jsReady = ref(false);
const reducedMotion = ref(false);

// ============================================================================
// Module 1: Hero Auto-Cycling 4-Style Reel + 3D Pointer Parallax
// ============================================================================
const activeStyleIdx = ref(0);
const styleSlideDir = ref<'lp-slide-next' | 'lp-slide-prev'>('lp-slide-next');
const heroPaused = ref(false);
const heroCycleTick = ref(0);
const activeStyle = computed(() => styleShowcases[activeStyleIdx.value] ?? styleShowcases[0]!);

function selectHeroStyle(nextIdx: number) {
  if (nextIdx === activeStyleIdx.value) return;
  styleSlideDir.value = nextIdx > activeStyleIdx.value ? 'lp-slide-next' : 'lp-slide-prev';
  activeStyleIdx.value = nextIdx;
  heroCycleTick.value++;
}

const heroTilt = ref({ x: 0, y: 0 });
function onStagePointerMove(event: PointerEvent) {
  if (reducedMotion.value) return;
  const el = event.currentTarget as HTMLElement | null;
  if (!el) return;
  const rect = el.getBoundingClientRect();
  const nx = (event.clientX - rect.left) / rect.width - 0.5;
  const ny = (event.clientY - rect.top) / rect.height - 0.5;
  heroTilt.value = { x: Number((-ny * 4.2).toFixed(2)), y: Number((nx * 5.2).toFixed(2)) };
}
function onStagePointerLeave() {
  heroTilt.value = { x: 0, y: 0 };
}

const heroCompanionFrames: Record<StylePreset, { src: string; caption: string }> = {
  CN_COLOR_CLEARLINE: {
    src: '/assets/showcase/cn-page-3.jpg',
    caption: '落日银杏道并肩收尾 · 左到右彩页',
  },
  KR_COLOR_WEBTOON: {
    src: '/assets/showcase/kr-strip-3.jpg',
    caption: '情绪留白与转场收尾 · 手机竖屏长条',
  },
  JP_MONO_TONE: {
    src: '/assets/showcase/jp-page-2.jpg',
    caption: '黑白墨线与网点特写 · 右到左分页',
  },
  ANIME_3D: {
    src: '/assets/showcase/3d-page-2.jpg',
    caption: '人物特征与复古相机细节 · 立体光影',
  },
};

const activeCompanion = computed(() => heroCompanionFrames[activeStyle.value.id]);

// ============================================================================
// Module 2: Sumi Ink Workbench — Cursor Spotlight, Streaming & Custom Popovers
// ============================================================================
const activePresetIdx = ref(0);
const presetSlideDir = ref<'lp-slide-next' | 'lp-slide-prev'>('lp-slide-next');
const sandboxPrompt = ref(promptPresets[0]!.prompt);
const sandboxStyle = ref<StylePreset>(promptPresets[0]!.stylePreset);
const sandboxReading = ref<ReadingPreset>(promptPresets[0]!.readingPreset);
const openPopover = ref<'style' | 'reading' | null>(null);
const wbSpot = ref({ x: '50%', y: '40%' });

const leadCharacters = [
  { id: 'zhixia', name: '沈知夏', role: '学姐', avatar: '/assets/comic/zhixia-3d-face.jpg' },
  { id: 'linchuan', name: '林川', role: '新生', avatar: '/assets/showcase/view-front.jpg' },
] as const;
const activeLeadIdx = ref(0);
const activeLead = computed(() => leadCharacters[activeLeadIdx.value] ?? leadCharacters[0]);
function cycleLead() {
  activeLeadIdx.value = (activeLeadIdx.value + 1) % leadCharacters.length;
}

const readingOptions: { id: ReadingPreset; name: string; note: string }[] = [
  { id: 'CN_PAGE', name: '国漫彩页（左到右翻页）', note: '双列或多格分页，适合常规画册阅读' },
  { id: 'KR_STRIP', name: '韩漫条漫（竖屏长条）', note: '自动纵向留白，适合手机上下滑读' },
  { id: 'JP_PAGE', name: '日漫页漫（右到左翻页）', note: '传统右翻格序，同格台词自然连读' },
];

const sandboxStyleMeta = computed(
  () => styleShowcases.find(s => s.id === sandboxStyle.value) ?? styleShowcases[0]!,
);
const sandboxReadingMeta = computed(
  () => readingOptions.find(r => r.id === sandboxReading.value) ?? readingOptions[0]!,
);

let streamRaf = 0;
function stopPromptStream() {
  if (streamRaf) {
    cancelAnimationFrame(streamRaf);
    streamRaf = 0;
  }
}

function streamPromptText(target: string) {
  stopPromptStream();
  if (reducedMotion.value || typeof window === 'undefined') {
    sandboxPrompt.value = target;
    return;
  }
  const start = performance.now();
  const duration = 300;
  const tick = (now: number) => {
    const progress = Math.min(1, (now - start) / duration);
    const eased = 1 - Math.pow(1 - progress, 2.2);
    const chars = Math.max(1, Math.round(target.length * eased));
    sandboxPrompt.value = target.slice(0, chars);
    if (progress < 1) {
      streamRaf = requestAnimationFrame(tick);
    } else {
      sandboxPrompt.value = target;
      streamRaf = 0;
    }
  };
  streamRaf = requestAnimationFrame(tick);
}

function selectPromptPreset(idx: number) {
  const found = promptPresets[idx];
  if (!found) return;
  if (idx !== activePresetIdx.value) {
    presetSlideDir.value = idx > activePresetIdx.value ? 'lp-slide-next' : 'lp-slide-prev';
  }
  activePresetIdx.value = idx;
  sandboxStyle.value = found.stylePreset;
  sandboxReading.value = found.readingPreset;
  streamPromptText(found.prompt);
}

function chooseSandboxStyle(id: StylePreset) {
  const prevIdx = styleShowcases.findIndex(s => s.id === sandboxStyle.value);
  const nextIdx = styleShowcases.findIndex(s => s.id === id);
  if (nextIdx !== prevIdx) {
    presetSlideDir.value = nextIdx > prevIdx ? 'lp-slide-next' : 'lp-slide-prev';
  }
  sandboxStyle.value = id;
  openPopover.value = null;
}

function chooseSandboxReading(id: ReadingPreset) {
  sandboxReading.value = id;
  openPopover.value = null;
}

function togglePopover(which: 'style' | 'reading') {
  openPopover.value = openPopover.value === which ? null : which;
}

function onWorkbenchMove(event: PointerEvent) {
  const el = event.currentTarget as HTMLElement | null;
  if (!el) return;
  const rect = el.getBoundingClientRect();
  wbSpot.value = {
    x: `${Math.round(event.clientX - rect.left)}px`,
    y: `${Math.round(event.clientY - rect.top)}px`,
  };
}

function launchFromSandbox() {
  stopPromptStream();
  emit('enter-studio', {
    storyBrief: sandboxPrompt.value.trim(),
    stylePreset: sandboxStyle.value,
    readingPreset: sandboxReading.value,
    step: 'story',
  });
}

// ============================================================================
// Module 3: Character Consistency — Live Interactive Curtain Wipe + 4-View Tabs
// ============================================================================
type ConsistencyKey = 'wipe' | 'front' | 'left' | 'back';
const consistencyOptions: { id: ConsistencyKey; label: string; src: string; caption: string }[] = [
  {
    id: 'wipe',
    label: '换装拉帘',
    src: '/assets/showcase/outfit-orig.jpg',
    caption: '左右移动滑杆实时比对：校服切换针织衫，五官、发色与月牙发夹分毫不差',
  },
  {
    id: 'front',
    label: '正面基准',
    src: '/assets/showcase/view-front.jpg',
    caption: '正面招呼实测，人物神态与银杏街道光影自然融合',
  },
  {
    id: 'left',
    label: '左侧视角',
    src: '/assets/showcase/view-left.jpg',
    caption: '侧脸镜头自动取用左侧参考，轮廓与发型稳定衔接',
  },
  {
    id: 'back',
    label: '背面视角',
    src: '/assets/showcase/view-back.jpg',
    caption: '背影镜头取用背面参考，服装细节与发尾连贯',
  },
];
const consistencyIdx = ref(0);
const consistencySlideDir = ref<'lp-slide-next' | 'lp-slide-prev'>('lp-slide-next');
const activeConsistency = computed(
  () => consistencyOptions[consistencyIdx.value] ?? consistencyOptions[0]!,
);

const wipePercent = ref(52);
const wipeInteracting = ref(false);

function selectConsistency(idx: number) {
  if (idx === consistencyIdx.value) return;
  consistencySlideDir.value = idx > consistencyIdx.value ? 'lp-slide-next' : 'lp-slide-prev';
  consistencyIdx.value = idx;
}

function updateWipeFromEvent(event: PointerEvent) {
  const el = event.currentTarget as HTMLElement | null;
  if (!el) return;
  const rect = el.getBoundingClientRect();
  const pct = ((event.clientX - rect.left) / rect.width) * 100;
  wipePercent.value = Math.max(8, Math.min(92, Number(pct.toFixed(1))));
}

function onWipeEnter(event: PointerEvent) {
  wipeInteracting.value = true;
  updateWipeFromEvent(event);
}

function onWipeMove(event: PointerEvent) {
  if (!wipeInteracting.value && event.pointerType === 'mouse') {
    wipeInteracting.value = true;
  }
  if (wipeInteracting.value) {
    updateWipeFromEvent(event);
  }
}

function onWipeLeave() {
  wipeInteracting.value = false;
}

// ============================================================================
// Module 4A: Prop Continuity — 3D Overlapping 2-Card Interactive Deck
// ============================================================================
const propOptions: { id: 'visible' | 'occluded'; label: string; src: string; caption: string }[] = [
  {
    id: 'visible',
    label: '道具可见',
    src: '/assets/showcase/prop-visible.jpg',
    caption: '正面特写自动参考同一台复古相机，跨格外观一致',
  },
  {
    id: 'occluded',
    label: '镜头遮挡',
    src: '/assets/showcase/prop-occluded.jpg',
    caption: '背影行走标记遮挡后不再强行画出相机，画面自然不穿帮',
  },
];
const propIdx = ref(0);
const propPaused = ref(false);
const activeProp = computed(() => propOptions[propIdx.value] ?? propOptions[0]!);

function selectProp(idx: number) {
  propIdx.value = idx;
}

// ============================================================================
// Module 4B: Studio Workflow Auto-Advancing Cinema Stage
// ============================================================================
const activeStudioIdx = ref(0);
const studioSlideDir = ref<'lp-slide-next' | 'lp-slide-prev'>('lp-slide-next');
const studioPaused = ref(false);
const studioCycleTick = ref(0);
const activeStudioTab = computed(
  () => studioFrameTabs[activeStudioIdx.value] ?? studioFrameTabs[0]!,
);

function selectStudioTab(idx: number) {
  if (idx === activeStudioIdx.value) return;
  studioSlideDir.value = idx > activeStudioIdx.value ? 'lp-slide-next' : 'lp-slide-prev';
  activeStudioIdx.value = idx;
  studioCycleTick.value++;
}

// ============================================================================
// Module 5: Dual-Row Kinetic Marquee Gallery + Lightbox
// ============================================================================
const lightboxCard = ref<GalleryCard | null>(null);
function openLightbox(card: GalleryCard) {
  lightboxCard.value = card;
  lightboxDialog.value?.showModal();
}
function closeLightbox() {
  lightboxDialog.value?.close();
  lightboxCard.value = null;
}

// ============================================================================
// Module 6: Silky CSS-Grid FAQ Accordion
// ============================================================================
const openFaq = ref<number | null>(0);
function toggleFaq(index: number) {
  openFaq.value = openFaq.value === index ? null : index;
}

function goStudio(step?: Step) {
  mobileMenuOpen.value = false;
  emit('enter-studio', step ? { step } : undefined);
}

function openAuthDialog() {
  mobileMenuOpen.value = false;
  accountMenu.value?.open();
}

function scrollToSection(id: string) {
  mobileMenuOpen.value = false;
  const el = document.getElementById(id);
  if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

function onScroll() {
  scrolled.value = window.scrollY > 18;
}

function onDocPointerDown(event: PointerEvent) {
  if (
    openPopover.value &&
    workbenchSelectArea.value &&
    event.target instanceof Node &&
    !workbenchSelectArea.value.contains(event.target)
  ) {
    openPopover.value = null;
  }
}

function onDocKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape' && openPopover.value) {
    openPopover.value = null;
  }
}

let revealObserver: IntersectionObserver | null = null;
let heroTimer = 0;
let studioTimer = 0;
let propTimer = 0;
let wipeRaf = 0;

onMounted(() => {
  onScroll();
  window.addEventListener('scroll', onScroll, { passive: true });
  document.addEventListener('pointerdown', onDocPointerDown);
  document.addEventListener('keydown', onDocKeyDown);

  // Preload auto-cycling hero & studio frames so cross-dissolves never flash blank
  for (const s of styleShowcases) {
    const img1 = new Image();
    img1.src = s.cardImage;
    const img2 = new Image();
    img2.src = heroCompanionFrames[s.id].src;
  }
  for (const t of studioFrameTabs) {
    const img = new Image();
    img.src = t.src;
  }

  reducedMotion.value = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  if (!reducedMotion.value) {
    if ('IntersectionObserver' in window && rootEl.value) {
      jsReady.value = true;
      revealObserver = new IntersectionObserver(
        entries => {
          for (const entry of entries) {
            if (entry.isIntersecting) {
              entry.target.classList.add('is-visible');
              revealObserver?.unobserve(entry.target);
            }
          }
        },
        { threshold: 0.1, rootMargin: '0px 0px -32px 0px' },
      );
      rootEl.value.querySelectorAll('.lp-reveal').forEach(el => revealObserver?.observe(el));
    }

    heroTimer = window.setInterval(() => {
      if (!heroPaused.value && !document.hidden) {
        const next = (activeStyleIdx.value + 1) % styleShowcases.length;
        styleSlideDir.value = 'lp-slide-next';
        activeStyleIdx.value = next;
        heroCycleTick.value++;
      }
    }, 4800);

    studioTimer = window.setInterval(() => {
      if (!studioPaused.value && !document.hidden) {
        const next = (activeStudioIdx.value + 1) % studioFrameTabs.length;
        studioSlideDir.value = 'lp-slide-next';
        activeStudioIdx.value = next;
        studioCycleTick.value++;
      }
    }, 5000);

    propTimer = window.setInterval(() => {
      if (!propPaused.value && !document.hidden) {
        propIdx.value = propIdx.value === 0 ? 1 : 0;
      }
    }, 5400);

    const animateWipe = (now: number) => {
      if (!wipeInteracting.value && consistencyIdx.value === 0 && !document.hidden) {
        wipePercent.value = Number((50 + Math.sin(now / 1150) * 20).toFixed(1));
      }
      wipeRaf = requestAnimationFrame(animateWipe);
    };
    wipeRaf = requestAnimationFrame(animateWipe);
  }
});

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll);
  document.removeEventListener('pointerdown', onDocPointerDown);
  document.removeEventListener('keydown', onDocKeyDown);
  revealObserver?.disconnect();
  stopPromptStream();
  if (heroTimer) clearInterval(heroTimer);
  if (studioTimer) clearInterval(studioTimer);
  if (propTimer) clearInterval(propTimer);
  if (wipeRaf) cancelAnimationFrame(wipeRaf);
});
</script>

<template>
  <div ref="rootEl" class="lp-editorial" :class="{ 'js-ready': jsReady }">
    <!-- Borderless Header Bleeding Over y = 0 -->
    <header class="lp-nav" :class="{ scrolled }">
      <div class="lp-nav-inner">
        <a
          href="#top"
          class="lp-brand"
          aria-label="映想漫画首页"
          @click.prevent="scrollToSection('top')"
        >
          <img src="/assets/brand/cat-muse-logo.png" alt="" width="34" height="34">
          <span>映想漫画</span>
        </a>

        <nav class="lp-nav-links" aria-label="页面导航">
          <a href="#workbench" @click.prevent="scrollToSection('workbench')">试写一话</a>
          <a href="#consistency" @click.prevent="scrollToSection('consistency')">角色锚定</a>
          <a href="#studio-proof" @click.prevent="scrollToSection('studio-proof')">工作台与导出</a>
          <a href="#gallery" @click.prevent="scrollToSection('gallery')">实测成片</a>
          <a href="#faq" @click.prevent="scrollToSection('faq')">常见问题</a>
        </nav>

        <div class="lp-nav-actions">
          <button type="button" class="lp-nav-login" @click="openAuthDialog">
            {{ auth.state.user ? auth.state.user.username : '登录' }}
          </button>
          <button type="button" class="lp-btn lp-btn-primary" @click="goStudio()">
            <span>{{ auth.state.user ? '进入工作台' : '开始创作' }}</span>
            <ArrowRight :size="16" :stroke-width="2.1" class="lp-btn-arrow" aria-hidden="true" />
          </button>
        </div>

        <button
          type="button"
          class="lp-mobile-toggle"
          :aria-expanded="mobileMenuOpen"
          aria-label="打开菜单"
          @click="mobileMenuOpen = !mobileMenuOpen"
        >
          <Menu v-if="!mobileMenuOpen" :size="22" :stroke-width="2" />
          <X v-else :size="22" :stroke-width="2" />
        </button>
      </div>
    </header>

    <!-- Mobile Navigation Drawer -->
    <Transition name="lp-drawer">
      <div v-if="mobileMenuOpen" class="lp-mobile-drawer" role="dialog" aria-label="导航菜单">
        <a href="#workbench" @click.prevent="scrollToSection('workbench')">试写一话</a>
        <a href="#consistency" @click.prevent="scrollToSection('consistency')">角色锚定</a>
        <a href="#studio-proof" @click.prevent="scrollToSection('studio-proof')">工作台与导出</a>
        <a href="#gallery" @click.prevent="scrollToSection('gallery')">实测成片</a>
        <a href="#faq" @click.prevent="scrollToSection('faq')">常见问题</a>
        <div class="lp-mobile-drawer-actions">
          <button type="button" class="lp-btn lp-btn-ghost" @click="openAuthDialog">
            {{ auth.state.user ? auth.state.user.username : '登录账号' }}
          </button>
          <button type="button" class="lp-btn lp-btn-primary" @click="goStudio()">
            <span>开始创作</span>
            <ArrowRight :size="16" :stroke-width="2.1" aria-hidden="true" />
          </button>
        </div>
      </div>
    </Transition>

    <!-- Hidden AccountMenu providing the real auth modal -->
    <div class="lp-hidden-auth">
      <AccountMenu ref="accountMenu" :has-unsaved-changes="false" />
    </div>

    <main>
      <!-- 1. Monumental Sculpted Serif Headline + React Bits Kinetic Aura + 3D Glare Manga Stage -->
      <section
        id="top"
        class="lp-hero"
        :style="{ '--hero-mx': heroSpot.x, '--hero-my': heroSpot.y, '--hero-active': heroSpot.active }"
        @pointermove="onHeroPointerMove"
        @pointerleave="onHeroPointerLeave"
      >
        <div class="lp-hero-grid-aura" aria-hidden="true" />
        <div class="lp-hero-header">
          <h1 class="lp-hero-title" aria-label="让每个人成为自己漫画的主角">
            <span class="lp-title-phrase" aria-hidden="true">
              <span
                v-for="(ch, idx) in heroMainChars"
                :key="`m-${idx}`"
                class="lp-blur-char"
                :style="{ '--ci': idx }"
              >{{ ch }}</span>
            </span><span class="lp-title-phrase lp-title-accent lp-shiny-accent" aria-hidden="true">
              <span
                v-for="(ch, idx) in heroAccentChars"
                :key="`a-${idx}`"
                class="lp-blur-char"
                :style="{ '--ci': idx + heroMainChars.length }"
              >{{ ch }}</span>
            </span>
          </h1>
          <button
            type="button"
            class="lp-btn lp-btn-primary lp-hero-cta lp-magnet"
            @pointermove="onMagnetMove"
            @pointerleave="onMagnetLeave"
            @click="goStudio()"
          >
            <span>开始创作你的第一话</span>
            <ArrowRight :size="17" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
          </button>
        </div>

        <!-- Wide Interactive Manga Proof Stage Visible Above the Fold -->
        <div
          class="lp-stage-wrap"
          @mouseenter="heroPaused = true"
          @mouseleave="heroPaused = false; onStagePointerLeave()"
          @pointermove="onStagePointerMove"
        >
          <div class="lp-stage-toolbar">
            <div
              class="lp-segmented"
              role="tablist"
              aria-label="切换四大真实画风实测"
              :style="{ '--seg-count': styleShowcases.length, '--seg-idx': activeStyleIdx }"
            >
              <span class="lp-seg-glider" aria-hidden="true">
                <span
                  :key="heroCycleTick"
                  class="lp-seg-progress"
                  :class="{ paused: heroPaused || reducedMotion }"
                />
              </span>
              <button
                v-for="(item, idx) in styleShowcases"
                :key="item.id"
                type="button"
                role="tab"
                class="lp-seg-item"
                :class="{ active: activeStyleIdx === idx }"
                :aria-selected="activeStyleIdx === idx"
                :aria-label="item.name"
                @click="selectHeroStyle(idx)"
              >
                <span class="lp-seg-full">{{ item.name }}</span>
                <span class="lp-seg-short" aria-hidden="true">{{ item.shortName }}</span>
              </button>
            </div>
          </div>

          <div class="lp-crossfade-slot">
            <Transition :name="styleSlideDir">
              <div
                :key="activeStyle.id"
                class="lp-stage-canvas"
                :style="{ '--tilt-x': `${heroTilt.x}deg`, '--tilt-y': `${heroTilt.y}deg` }"
              >
              <figure class="lp-stage-spread lp-stage-primary">
                <div
                  class="lp-stage-frame lp-rb-tilt"
                  @pointermove="onSpreadTiltMove"
                  @pointerleave="onSpreadTiltLeave"
                >
                  <img
                    :src="activeStyle.cardImage"
                    :alt="`${activeStyle.name} 实测首页成片`"
                    class="lp-stage-img"
                  >
                  <span class="lp-glare-layer" aria-hidden="true" />
                </div>
              </figure>

              <figure class="lp-stage-spread lp-stage-secondary">
                <div
                  class="lp-stage-frame lp-rb-tilt"
                  @pointermove="onSpreadTiltMove"
                  @pointerleave="onSpreadTiltLeave"
                >
                  <img
                    :src="activeCompanion.src"
                    :alt="`${activeStyle.name} 实测延展页`"
                    class="lp-stage-img"
                  >
                  <span class="lp-glare-layer" aria-hidden="true" />
                </div>
              </figure>

              <aside class="lp-stage-notes">
                <h3>{{ activeStyle.name }}</h3>
                <ul class="lp-plain-list">
                  <li v-for="spec in activeStyle.specs" :key="spec">{{ spec }}</li>
                </ul>
                <button
                  type="button"
                  class="lp-text-action"
                  @click="emit('enter-studio', { stylePreset: activeStyle.id, readingPreset: activeStyle.readingPreset, step: 'story' })"
                >
                  <span>用此画风开始构思</span>
                  <ArrowRight :size="16" :stroke-width="2.1" class="lp-btn-arrow" aria-hidden="true" />
                </button>
                </aside>
              </div>
            </Transition>
          </div>
        </div>
      </section>

      <!-- 2. Full-Bleed Sumi Ink Band: Magic Bento Border Glow + Custom Dark Popovers -->
      <section
        id="workbench"
        class="lp-ink-band"
        :style="{ '--wb-mx': wbSpot.x, '--wb-my': wbSpot.y }"
        @pointermove="onWorkbenchMove"
      >
        <div class="lp-ink-dotgrid" aria-hidden="true" />
        <div class="lp-ink-spotlight" aria-hidden="true" />
        <div class="lp-container lp-reveal">
          <div class="lp-section-intro">
            <h2>把一句话拆成八格分镜</h2>
          </div>

          <div
            ref="workbenchGridRef"
            class="lp-workbench-grid"
            @pointermove="wbBento.onPointerMove"
            @pointerleave="wbBento.onPointerLeave"
          >
            <div class="lp-workbench-editor lp-ink-bento-card" data-bento-card>
              <span class="lp-bento-border" aria-hidden="true" />
              <span class="lp-bento-glow" aria-hidden="true" />
              <div
                class="lp-segmented lp-segmented-dark"
                role="tablist"
                aria-label="选择示例故事"
                :style="{ '--seg-count': promptPresets.length, '--seg-idx': activePresetIdx }"
              >
                <span class="lp-seg-glider" aria-hidden="true" />
                <button
                  v-for="(preset, idx) in promptPresets"
                  :key="preset.id"
                  type="button"
                  role="tab"
                  class="lp-seg-item"
                  :class="{ active: activePresetIdx === idx }"
                  :aria-selected="activePresetIdx === idx"
                  @click="selectPromptPreset(idx)"
                >
                  {{ preset.label }}
                </button>
              </div>

              <div class="lp-field-row">
                <label class="lp-field-label" for="lp-story-input">故事梗概</label>
                <button
                  type="button"
                  class="lp-lead-chip"
                  :aria-label="`切换参考主角，当前：${activeLead.name}`"
                  @click="cycleLead"
                >
                  <img :src="activeLead.avatar" :alt="activeLead.name" class="lp-lead-avatar">
                  <span>锁定主角：<strong>{{ activeLead.name }}</strong></span>
                </button>
              </div>
              <textarea
                id="lp-story-input"
                v-model="sandboxPrompt"
                rows="4"
                class="lp-textarea"
                placeholder="例如：雨夜的街角书店，主角推开门发现老朋友正在画自己十年前的故事..."
                @focus="stopPromptStream"
                @keydown.meta.enter.prevent="launchFromSandbox"
                @keydown.ctrl.enter.prevent="launchFromSandbox"
              />

              <!-- Custom Animated Dark Frosted Popover Selectors (Clean Single-Line Options) -->
              <div ref="workbenchSelectArea" class="lp-workbench-controls">
                <div class="lp-custom-select">
                  <span class="lp-select-caption">选择画风</span>
                  <button
                    type="button"
                    class="lp-select-trigger"
                    :class="{ open: openPopover === 'style' }"
                    aria-haspopup="listbox"
                    :aria-expanded="openPopover === 'style'"
                    aria-label="选择画风"
                    @click="togglePopover('style')"
                  >
                    <span>{{ sandboxStyleMeta.name }}</span>
                    <ChevronDown :size="17" :stroke-width="2" class="lp-select-caret" aria-hidden="true" />
                  </button>
                  <Transition name="lp-pop">
                    <div
                      v-if="openPopover === 'style'"
                      class="lp-select-menu"
                      role="listbox"
                      aria-label="画风列表"
                    >
                      <button
                        v-for="style in styleShowcases"
                        :key="style.id"
                        type="button"
                        role="option"
                        class="lp-select-option"
                        :class="{ selected: sandboxStyle === style.id }"
                        :aria-selected="sandboxStyle === style.id"
                        @click="chooseSandboxStyle(style.id)"
                      >
                        <strong>{{ style.name }}</strong>
                        <Check
                          v-if="sandboxStyle === style.id"
                          :size="16"
                          :stroke-width="2.4"
                          class="lp-select-check"
                          aria-hidden="true"
                        />
                      </button>
                    </div>
                  </Transition>
                </div>

                <div class="lp-custom-select">
                  <span class="lp-select-caption">阅读版式</span>
                  <button
                    type="button"
                    class="lp-select-trigger"
                    :class="{ open: openPopover === 'reading' }"
                    aria-haspopup="listbox"
                    :aria-expanded="openPopover === 'reading'"
                    aria-label="选择阅读版式"
                    @click="togglePopover('reading')"
                  >
                    <span>{{ sandboxReadingMeta.name }}</span>
                    <ChevronDown :size="17" :stroke-width="2" class="lp-select-caret" aria-hidden="true" />
                  </button>
                  <Transition name="lp-pop">
                    <div
                      v-if="openPopover === 'reading'"
                      class="lp-select-menu"
                      role="listbox"
                      aria-label="阅读版式列表"
                    >
                      <button
                        v-for="opt in readingOptions"
                        :key="opt.id"
                        type="button"
                        role="option"
                        class="lp-select-option"
                        :class="{ selected: sandboxReading === opt.id }"
                        :aria-selected="sandboxReading === opt.id"
                        @click="chooseSandboxReading(opt.id)"
                      >
                        <strong>{{ opt.name }}</strong>
                        <Check
                          v-if="sandboxReading === opt.id"
                          :size="16"
                          :stroke-width="2.4"
                          class="lp-select-check"
                          aria-hidden="true"
                        />
                      </button>
                    </div>
                  </Transition>
                </div>
              </div>

              <button
                type="button"
                class="lp-btn lp-btn-primary lp-workbench-submit lp-magnet"
                @pointermove="onMagnetMove"
                @pointerleave="onMagnetLeave"
                @click="launchFromSandbox"
              >
                <span>带入工作台生成分镜</span>
                <ArrowRight :size="17" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>

            <Transition :name="presetSlideDir" mode="out-in">
              <figure :key="sandboxStyleMeta.id" class="lp-workbench-preview">
                <div
                  class="lp-workbench-sheet lp-ink-bento-card lp-rb-tilt"
                  data-bento-card
                  @pointermove="onSpreadTiltMove"
                  @pointerleave="onSpreadTiltLeave"
                >
                  <span class="lp-bento-border" aria-hidden="true" />
                  <img
                    :src="sandboxStyleMeta.cardImage"
                    :alt="`${sandboxStyleMeta.name} 实时参考效果`"
                  >
                  <span class="lp-glare-layer" aria-hidden="true" />
                </div>
              </figure>
            </Transition>
          </div>
        </div>
      </section>

      <!-- 3. Character Consistency: Live Interactive Curtain Wipe Slider + Interactive Feature Rows -->
      <section id="consistency" class="lp-stone-band">
        <div class="lp-container lp-reveal">
          <div class="lp-editorial-split">
            <div class="lp-editorial-copy">
              <h2>换角度、换服装，依然是同一位主角</h2>

              <div class="lp-ruled-list" role="group" aria-label="核心一致性能力">
                <button
                  type="button"
                  class="lp-ruled-btn"
                  :class="{ active: consistencyIdx === 0 }"
                  @click="selectConsistency(0)"
                >
                  <span class="lp-ruled-num">01</span>
                  <strong>单格独立换装</strong>
                </button>
                <button
                  type="button"
                  class="lp-ruled-btn"
                  :class="{ active: consistencyIdx === 1 || consistencyIdx === 2 }"
                  @click="selectConsistency(consistencyIdx === 1 ? 2 : 1)"
                >
                  <span class="lp-ruled-num">02</span>
                  <strong>四向角度自动匹配</strong>
                </button>
                <button
                  type="button"
                  class="lp-ruled-btn"
                  :class="{ active: consistencyIdx === 3 }"
                  @click="selectConsistency(3)"
                >
                  <span class="lp-ruled-num">03</span>
                  <strong>随时回退上一张</strong>
                </button>
              </div>

              <button
                type="button"
                class="lp-btn lp-btn-primary lp-magnet"
                @pointermove="onMagnetMove"
                @pointerleave="onMagnetLeave"
                @click="goStudio('characters')"
              >
                <span>去配置角色参考</span>
                <ArrowRight :size="16" :stroke-width="2.1" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>

            <div class="lp-editorial-stage">
              <div
                class="lp-segmented"
                role="tablist"
                aria-label="切换角色视角与换装实测"
                :style="{ '--seg-count': consistencyOptions.length, '--seg-idx': consistencyIdx }"
              >
                <span class="lp-seg-glider" aria-hidden="true" />
                <button
                  v-for="(opt, idx) in consistencyOptions"
                  :key="opt.id"
                  type="button"
                  role="tab"
                  class="lp-seg-item"
                  :class="{ active: consistencyIdx === idx }"
                  :aria-selected="consistencyIdx === idx"
                  @click="selectConsistency(idx)"
                >
                  {{ opt.label }}
                </button>
              </div>

              <Transition :name="consistencySlideDir" mode="out-in">
                <!-- Interactive Before/After Curtain Wipe Slider -->
                <figure
                  v-if="activeConsistency.id === 'wipe'"
                  key="wipe-stage"
                  class="lp-media-figure"
                >
                  <div
                    class="lp-wipe-stage"
                    :style="{ '--wipe': `${wipePercent}%` }"
                    aria-label="左右滑动对比换装前后造型一致性"
                    @pointerenter="onWipeEnter"
                    @pointermove="onWipeMove"
                    @pointerdown="onWipeEnter"
                    @pointerleave="onWipeLeave"
                  >
                    <img
                      src="/assets/showcase/outfit-knit.jpg"
                      alt="单格换装针织衫效果"
                      class="lp-wipe-base"
                    >
                    <img
                      src="/assets/showcase/outfit-orig.jpg"
                      alt="原装黑白校服效果"
                      class="lp-wipe-overlay"
                    >
                    <div class="lp-wipe-divider" aria-hidden="true">
                      <span class="lp-wipe-handle">
                        <MoveHorizontal :size="16" :stroke-width="2.2" />
                      </span>
                    </div>
                  </div>
                </figure>

                <figure v-else :key="activeConsistency.id" class="lp-media-figure lp-ratio-4x3">
                  <img
                    :src="activeConsistency.src"
                    :alt="activeConsistency.label"
                  >
                </figure>
              </Transition>
            </div>
          </div>
        </div>
      </section>

      <!-- 4. Prop 3D Overlapping Card Deck + Auto-Advancing Studio Cinema Stage -->
      <section id="studio-proof" class="lp-white-band">
        <div class="lp-container">
          <!-- Row A: Prop Continuity 3D Stacked Deck -->
          <div
            class="lp-editorial-split lp-editorial-reverse lp-reveal"
            @mouseenter="propPaused = true"
            @mouseleave="propPaused = false"
          >
            <div class="lp-editorial-stage">
              <div
                class="lp-segmented"
                role="tablist"
                aria-label="切换道具可见与遮挡状态"
                :style="{ '--seg-count': propOptions.length, '--seg-idx': propIdx }"
              >
                <span class="lp-seg-glider" aria-hidden="true" />
                <button
                  v-for="(opt, idx) in propOptions"
                  :key="opt.id"
                  type="button"
                  role="tab"
                  class="lp-seg-item"
                  :class="{ active: propIdx === idx }"
                  :aria-selected="propIdx === idx"
                  @click="selectProp(idx)"
                >
                  {{ opt.label }}
                </button>
              </div>

              <figure class="lp-media-figure">
                <div class="lp-deck-stage">
                  <button
                    v-for="(opt, idx) in propOptions"
                    :key="opt.id"
                    type="button"
                    class="lp-deck-card"
                    :class="propIdx === idx ? 'is-front' : 'is-back'"
                    :aria-label="`切换到${opt.label}`"
                    @click="selectProp(propIdx === idx ? (idx === 0 ? 1 : 0) : idx)"
                  >
                    <img :src="opt.src" :alt="opt.label">
                  </button>
                </div>
              </figure>
            </div>

            <div class="lp-editorial-copy">
              <h2>关键道具跨格连贯，遮挡自然不穿帮</h2>
              <button
                type="button"
                class="lp-btn lp-btn-primary lp-magnet"
                @pointermove="onMagnetMove"
                @pointerleave="onMagnetLeave"
                @click="goStudio('storyboard')"
              >
                <span>打开分镜脚本台</span>
                <ArrowRight :size="16" :stroke-width="2.1" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>
          </div>

          <hr class="lp-divider">

          <!-- Row B: Auto-Advancing Studio Cinema Tabs -->
          <div
            class="lp-studio-showcase lp-reveal"
            @mouseenter="studioPaused = true"
            @mouseleave="studioPaused = false"
          >
            <div class="lp-studio-header">
              <h2>改台词不重画底图，一键导出高清成片</h2>
              <button
                type="button"
                class="lp-btn lp-btn-primary lp-magnet"
                @pointermove="onMagnetMove"
                @pointerleave="onMagnetLeave"
                @click="goStudio('reader')"
              >
                <span>体验沉浸阅读与导出</span>
                <ArrowRight :size="16" :stroke-width="2.1" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>

            <div
              class="lp-underline-tabs"
              role="tablist"
              aria-label="浏览工作台核心界面"
              :style="{ '--tab-count': studioFrameTabs.length, '--tab-idx': activeStudioIdx }"
            >
              <button
                v-for="(tab, idx) in studioFrameTabs"
                :key="tab.id"
                type="button"
                role="tab"
                class="lp-underline-tab"
                :class="{ active: activeStudioIdx === idx }"
                :aria-selected="activeStudioIdx === idx"
                @click="selectStudioTab(idx)"
              >
                {{ tab.label }}
              </button>
              <span class="lp-underline-glider" aria-hidden="true">
                <span
                  :key="studioCycleTick"
                  class="lp-underline-progress"
                  :class="{ paused: studioPaused || reducedMotion }"
                />
              </span>
            </div>

            <div class="lp-crossfade-slot">
              <Transition :name="studioSlideDir">
                <figure :key="activeStudioTab.id" class="lp-studio-frame">
                  <div class="lp-studio-viewport" @click="goStudio(activeStudioTab.step)">
                    <img
                      :src="activeStudioTab.src"
                      :alt="activeStudioTab.label"
                    >
                  </div>
                </figure>
              </Transition>
            </div>
          </div>
        </div>
      </section>

      <!-- 5. Dual-Row Infinite Opposite-Direction Kinetic Gallery Ribbon -->
      <section id="gallery" class="lp-stone-band lp-gallery-section">
        <div class="lp-container lp-reveal">
          <div class="lp-section-intro">
            <h2>真实生成的八格成片</h2>
          </div>
        </div>

        <div class="lp-marquee-shell lp-reveal" aria-label="真实成片流动展廊">
          <!-- Row A: Glides Left -->
          <div class="lp-marquee-track lp-marquee-left">
            <div v-for="loop in 2" :key="`ra-${loop}`" class="lp-marquee-group" :aria-hidden="loop === 2 ? 'true' : undefined">
              <button
                v-for="card in galleryRowA"
                :key="`${loop}-${card.id}`"
                type="button"
                class="lp-marquee-card lp-aspect-page lp-rb-tilt"
                :tabindex="loop === 2 ? -1 : 0"
                @pointermove="onCardTiltMove"
                @pointerleave="onCardTiltLeave"
                @click="openLightbox(card)"
              >
                <div class="lp-marquee-thumb">
                  <img :src="card.src" :alt="card.title" decoding="async">
                  <span class="lp-glare-layer" aria-hidden="true" />
                </div>
                <div class="lp-gallery-meta">
                  <strong>{{ card.title }}</strong>
                  <span>{{ card.styleName }}</span>
                </div>
              </button>
            </div>
          </div>

          <!-- Row B: Glides Right -->
          <div class="lp-marquee-track lp-marquee-right">
            <div v-for="loop in 2" :key="`rb-${loop}`" class="lp-marquee-group" :aria-hidden="loop === 2 ? 'true' : undefined">
              <button
                v-for="card in galleryRowB"
                :key="`${loop}-${card.id}`"
                type="button"
                class="lp-marquee-card lp-rb-tilt"
                :class="card.aspect === 'wide' ? 'lp-aspect-wide' : 'lp-aspect-page'"
                :tabindex="loop === 2 ? -1 : 0"
                @pointermove="onCardTiltMove"
                @pointerleave="onCardTiltLeave"
                @click="openLightbox(card)"
              >
                <div class="lp-marquee-thumb">
                  <img :src="card.src" :alt="card.title" decoding="async">
                  <span class="lp-glare-layer" aria-hidden="true" />
                </div>
                <div class="lp-gallery-meta">
                  <strong>{{ card.title }}</strong>
                  <span>{{ card.styleName }}</span>
                </div>
              </button>
            </div>
          </div>
        </div>
      </section>

      <!-- 6. Minimal Editorial FAQ (Smooth CSS Grid Height Accordion + Active Rail) -->
      <section id="faq" class="lp-white-band">
        <div class="lp-container lp-reveal">
          <div class="lp-faq-layout">
            <div class="lp-faq-aside">
              <h2>常见问题</h2>
            </div>

            <div class="lp-faq-list">
              <div
                v-for="(item, idx) in faqItems"
                :key="item.q"
                class="lp-faq-row"
                :class="{ open: openFaq === idx }"
              >
                <button
                  type="button"
                  class="lp-faq-trigger"
                  :aria-expanded="openFaq === idx"
                  @click="toggleFaq(idx)"
                >
                  <span>{{ item.q }}</span>
                  <ChevronDown :size="18" :stroke-width="2" class="lp-faq-caret" aria-hidden="true" />
                </button>
                <div class="lp-faq-collapse" :aria-hidden="openFaq !== idx">
                  <div class="lp-faq-collapse-inner">
                    <p>{{ item.a }}</p>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- 7. Monumental Closing Sumi Ink Band with Cursor Dot-Grid Spotlight + Magnetic CTA -->
      <section
        class="lp-closing-band"
        :style="{ '--close-mx': closingSpot.x, '--close-my': closingSpot.y, '--close-active': closingSpot.active }"
        @pointermove="onClosingPointerMove"
        @pointerleave="onClosingPointerLeave"
      >
        <div class="lp-ink-dotgrid lp-closing-dotgrid" aria-hidden="true" />
        <div class="lp-closing-aura" aria-hidden="true" />
        <div class="lp-container lp-closing-inner lp-reveal">
          <h2>现在开始画你的第一话</h2>
          <button
            type="button"
            class="lp-btn lp-btn-primary lp-hero-cta lp-magnet lp-star-cta"
            @pointermove="onMagnetMove"
            @pointerleave="onMagnetLeave"
            @click="goStudio()"
          >
            <span>立即进入创作工作台</span>
            <ArrowRight :size="17" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
          </button>
        </div>
      </section>
    </main>

    <!-- Single-Line Architectural Footer -->
    <footer class="lp-footer">
      <div class="lp-container lp-footer-inner">
        <div class="lp-footer-brand">
          <img src="/assets/brand/cat-muse-logo.png" alt="" width="28" height="28">
          <span>映想漫画</span>
        </div>

        <nav class="lp-footer-nav" aria-label="快捷入口">
          <button type="button" @click="goStudio()">创作大厅</button>
          <button type="button" @click="goStudio('story')">构思与大纲</button>
          <button type="button" @click="goStudio('characters')">角色设定</button>
          <button type="button" @click="goStudio('storyboard')">分镜脚本</button>
          <button type="button" @click="goStudio('reader')">阅读预览</button>
          <button type="button" @click="openAuthDialog">账号登录</button>
        </nav>
      </div>
    </footer>

    <!-- Accessible Artwork Lightbox -->
    <dialog
      ref="lightboxDialog"
      class="lp-lightbox"
      aria-label="成片细节预览"
      @click.self="closeLightbox"
      @close="lightboxCard = null"
    >
      <div v-if="lightboxCard" class="lp-lightbox-inner">
        <div class="lp-lightbox-head">
          <div>
            <h3>{{ lightboxCard.title }}</h3>
            <p>{{ lightboxCard.styleName }}</p>
          </div>
          <button type="button" class="lp-lightbox-close" aria-label="关闭预览" @click="closeLightbox">
            <X :size="20" :stroke-width="2" />
          </button>
        </div>
        <div class="lp-lightbox-media">
          <img :src="lightboxCard.src" :alt="lightboxCard.title">
        </div>
        <div class="lp-lightbox-foot">
          <button
            type="button"
            class="lp-btn lp-btn-primary"
            @click="closeLightbox(); emit('enter-studio', { stylePreset: lightboxCard.stylePreset, readingPreset: lightboxCard.readingPreset, step: 'story' })"
          >
            <span>用同款画风开始创作</span>
            <ArrowRight :size="16" :stroke-width="2.1" class="lp-btn-arrow" aria-hidden="true" />
          </button>
        </div>
      </div>
    </dialog>
  </div>
</template>
