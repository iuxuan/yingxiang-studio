<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import {
  ArrowRight,
  ChevronDown,
  Menu,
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

const scrolled = ref(false);
const mobileMenuOpen = ref(false);

// Opening Hero Interactive Style Proof Stage
const activeStyleIdx = ref(0);
const activeStyle = computed(() => styleShowcases[activeStyleIdx.value] ?? styleShowcases[0]!);

const heroCompanionFrames: Record<StylePreset, { src: string; caption: string }> = {
  CN_COLOR_CLEARLINE: {
    src: '/assets/showcase/cn-page-3.jpg',
    caption: '落日银杏道并肩收尾 · 国漫左到右彩页',
  },
  KR_COLOR_WEBTOON: {
    src: '/assets/showcase/kr-strip-3.jpg',
    caption: '情绪留白与转场收束 · 手机竖屏长条',
  },
  JP_MONO_TONE: {
    src: '/assets/showcase/jp-page-2.jpg',
    caption: '纯黑白墨线与网点特写 · 日漫右到左分页',
  },
  ANIME_3D: {
    src: '/assets/showcase/3d-page-2.jpg',
    caption: '人物特征与复古相机锚定 · 3D 半写实',
  },
};

const activeCompanion = computed(() => heroCompanionFrames[activeStyle.value.id]);

// Section 2: Interactive Prompt Workbench (Sumi Ink Band)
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

// Section 3: Character Turnaround & Outfit Consistency Interactive Stage
type ConsistencyKey = 'orig' | 'knit' | 'left' | 'back';
const consistencyMode = ref<ConsistencyKey>('orig');
const consistencyOptions: { id: ConsistencyKey; label: string; src: string; caption: string }[] = [
  {
    id: 'orig',
    label: '原服装正面',
    src: '/assets/showcase/outfit-orig.jpg',
    caption: '同一角色设定下的标准黑白校服正面渲染',
  },
  {
    id: 'knit',
    label: '单格换装',
    src: '/assets/showcase/outfit-knit.jpg',
    caption: '仅修改本格服装描写，发色、五官与月牙发夹保持一致',
  },
  {
    id: 'left',
    label: '左侧视角',
    src: '/assets/showcase/view-left.jpg',
    caption: '自动匹配左侧参考图，侧脸轮廓与发型稳定衔接',
  },
  {
    id: 'back',
    label: '背面视角',
    src: '/assets/showcase/view-back.jpg',
    caption: '背影镜头调用背面参考，服装细节与发尾自然连贯',
  },
];
const activeConsistency = computed(
  () => consistencyOptions.find(o => o.id === consistencyMode.value) ?? consistencyOptions[0]!,
);

// Section 4A: Prop Visibility vs Occlusion Interactive Stage
const propMode = ref<'visible' | 'occluded'>('visible');
const propOptions: { id: 'visible' | 'occluded'; label: string; src: string; caption: string }[] = [
  {
    id: 'visible',
    label: '道具可见',
    src: '/assets/showcase/prop-visible.jpg',
    caption: '勾选可见时自动带入复古相机参考，外形跨格一致',
  },
  {
    id: 'occluded',
    label: '镜头遮挡',
    src: '/assets/showcase/prop-occluded.jpg',
    caption: '背影行走标记遮挡后不强行拼入道具，避免画面穿帮',
  },
];
const activeProp = computed(
  () => propOptions.find(o => o.id === propMode.value) ?? propOptions[0]!,
);

// Section 4B: Studio Workflow Underline Tabs
const activeStudioTabId = ref(studioFrameTabs[0]!.id);
const activeStudioTab = computed(
  () => studioFrameTabs.find(t => t.id === activeStudioTabId.value) ?? studioFrameTabs[0]!,
);

// Section 5: Curated Gallery Prints
const galleryPrints = computed<GalleryCard[]>(() => [
  galleryRowA[0]!,
  galleryRowA[1]!,
  galleryRowA[2]!,
  galleryRowA[3]!,
  galleryRowB[1]!,
  galleryRowA[4]!,
]);

const lightboxCard = ref<GalleryCard | null>(null);
function openLightbox(card: GalleryCard) {
  lightboxCard.value = card;
  lightboxDialog.value?.showModal();
}
function closeLightbox() {
  lightboxDialog.value?.close();
  lightboxCard.value = null;
}

// Section 6: Editorial FAQ Accordion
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

onMounted(() => {
  onScroll();
  window.addEventListener('scroll', onScroll, { passive: true });
});

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll);
});
</script>

<template>
  <div class="lp-editorial">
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
      <!-- 1. Centered Monumental Headline + Wide Interactive Comic Proof Stage -->
      <section id="top" class="lp-hero">
        <div class="lp-hero-header">
          <h1 class="lp-hero-title">让每个人成为自己漫画的主角</h1>
          <p class="lp-hero-subtitle">
            写下故事梗概，锁定角色四视图与独立对白层，一键导出高清彩页与条漫。
          </p>
          <button type="button" class="lp-btn lp-btn-primary lp-hero-cta" @click="goStudio()">
            <span>开始创作你的第一话</span>
            <ArrowRight :size="17" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
          </button>
        </div>

        <!-- Wide Interactive Manga Proof Stage Visible Above the Fold -->
        <div class="lp-stage-wrap">
          <div class="lp-stage-toolbar">
            <div class="lp-segmented" role="tablist" aria-label="切换四大真实画风实测">
              <button
                v-for="(item, idx) in styleShowcases"
                :key="item.id"
                type="button"
                role="tab"
                class="lp-seg-item"
                :class="{ active: activeStyleIdx === idx }"
                :aria-selected="activeStyleIdx === idx"
                @click="activeStyleIdx = idx"
              >
                {{ item.name }}
              </button>
            </div>
            <p class="lp-stage-summary">{{ activeStyle.tagline }}</p>
          </div>

          <div class="lp-stage-canvas">
            <figure class="lp-stage-spread lp-stage-primary">
              <div class="lp-stage-frame">
                <img
                  :key="activeStyle.cardImage"
                  :src="activeStyle.cardImage"
                  :alt="`${activeStyle.name} 实测首页成片`"
                  class="lp-stage-img"
                >
              </div>
              <figcaption>{{ activeStyle.pages[0]?.caption }}</figcaption>
            </figure>

            <figure class="lp-stage-spread lp-stage-secondary">
              <div class="lp-stage-frame">
                <img
                  :key="activeCompanion.src"
                  :src="activeCompanion.src"
                  :alt="`${activeStyle.name} 实测延展页`"
                  class="lp-stage-img"
                >
              </div>
              <figcaption>{{ activeCompanion.caption }}</figcaption>
            </figure>

            <aside class="lp-stage-notes">
              <h3>{{ activeStyle.name }}</h3>
              <p>{{ activeStyle.description }}</p>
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
        </div>
      </section>

      <!-- 2. Full-Bleed Deep Sumi Ink Band: Live Story-to-Storyboard Workbench -->
      <section id="workbench" class="lp-ink-band">
        <div class="lp-container">
          <div class="lp-section-intro">
            <h2>把一句话拆成八格分镜</h2>
            <p>输入你的故事或挑一个场景试写，直接带着画风与阅读版式进入工作台。</p>
          </div>

          <div class="lp-workbench-grid">
            <div class="lp-workbench-editor">
              <div class="lp-segmented lp-segmented-dark" role="tablist" aria-label="选择示例故事">
                <button
                  v-for="preset in promptPresets"
                  :key="preset.id"
                  type="button"
                  role="tab"
                  class="lp-seg-item"
                  :class="{ active: activePresetId === preset.id }"
                  :aria-selected="activePresetId === preset.id"
                  @click="selectPromptPreset(preset.id)"
                >
                  {{ preset.label }}
                </button>
              </div>

              <label class="lp-field-label" for="lp-story-input">故事梗概</label>
              <textarea
                id="lp-story-input"
                v-model="sandboxPrompt"
                rows="4"
                class="lp-textarea"
                placeholder="例如：雨夜的街角书店，主角推开门发现老朋友正在画自己十年前的故事..."
              />

              <div class="lp-workbench-controls">
                <label class="lp-select-field">
                  <span>选择画风</span>
                  <select v-model="sandboxStyle" aria-label="选择画风">
                    <option v-for="style in styleShowcases" :key="style.id" :value="style.id">
                      {{ style.name }}
                    </option>
                  </select>
                </label>

                <label class="lp-select-field">
                  <span>阅读版式</span>
                  <select v-model="sandboxReading" aria-label="选择阅读版式">
                    <option value="CN_PAGE">国漫彩页（左到右翻页）</option>
                    <option value="KR_STRIP">韩漫条漫（竖屏长条）</option>
                    <option value="JP_PAGE">日漫页漫（右到左翻页）</option>
                  </select>
                </label>
              </div>

              <button type="button" class="lp-btn lp-btn-primary lp-workbench-submit" @click="launchFromSandbox">
                <span>带入工作台生成分镜</span>
                <ArrowRight :size="17" :stroke-width="2.2" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>

            <figure class="lp-workbench-preview">
              <div class="lp-workbench-sheet">
                <img
                  :key="sandboxStyleMeta.cardImage"
                  :src="sandboxStyleMeta.cardImage"
                  :alt="`${sandboxStyleMeta.name} 实时参考效果`"
                >
              </div>
              <figcaption>{{ sandboxStyleMeta.name }} · {{ sandboxStyleMeta.tagline }}</figcaption>
            </figure>
          </div>
        </div>
      </section>

      <!-- 3. Asymmetric Editorial Spread on Cool Stone: Character Consistency -->
      <section id="consistency" class="lp-stone-band">
        <div class="lp-container">
          <div class="lp-editorial-split">
            <div class="lp-editorial-copy">
              <h2>换角度、换服装，依然是同一位主角</h2>
              <p>
                把角色外观设定、脸部参考与正左背右四视图独立归档。每格绘图按镜头视角自动匹配对应参考图，单格换装也不丢失辨识度。
              </p>

              <ul class="lp-ruled-list">
                <li>
                  <h3>四视图自动匹配</h3>
                  <p>正脸、侧脸与背影分别绑定对应参考版本，减少多格串脸。</p>
                </li>
                <li>
                  <h3>单格自由换装</h3>
                  <p>替换某一格服装描述时自动保留发色、五官与标志配饰。</p>
                </li>
                <li>
                  <h3>版本快照可追溯</h3>
                  <p>每次采用的成图自动记录参考快照，随时对照或一键恢复上一张。</p>
                </li>
              </ul>

              <button type="button" class="lp-btn lp-btn-primary" @click="goStudio('characters')">
                <span>去配置角色参考</span>
                <ArrowRight :size="16" :stroke-width="2.1" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>

            <div class="lp-editorial-stage">
              <div class="lp-segmented" role="tablist" aria-label="切换角色视角与换装实测">
                <button
                  v-for="opt in consistencyOptions"
                  :key="opt.id"
                  type="button"
                  role="tab"
                  class="lp-seg-item"
                  :class="{ active: consistencyMode === opt.id }"
                  :aria-selected="consistencyMode === opt.id"
                  @click="consistencyMode = opt.id"
                >
                  {{ opt.label }}
                </button>
              </div>

              <figure class="lp-media-figure lp-ratio-4x3">
                <img
                  :key="activeConsistency.src"
                  :src="activeConsistency.src"
                  :alt="activeConsistency.label"
                >
                <figcaption>{{ activeConsistency.caption }}</figcaption>
              </figure>
            </div>
          </div>
        </div>
      </section>

      <!-- 4. Crisp Gallery White Dual Editorial Proof: Prop Continuity & Reading/Export -->
      <section id="studio-proof" class="lp-white-band">
        <div class="lp-container">
          <!-- Row A: Prop Continuity -->
          <div class="lp-editorial-split lp-editorial-reverse">
            <div class="lp-editorial-stage">
              <div class="lp-segmented" role="tablist" aria-label="切换道具可见与遮挡状态">
                <button
                  v-for="opt in propOptions"
                  :key="opt.id"
                  type="button"
                  role="tab"
                  class="lp-seg-item"
                  :class="{ active: propMode === opt.id }"
                  :aria-selected="propMode === opt.id"
                  @click="propMode = opt.id"
                >
                  {{ opt.label }}
                </button>
              </div>

              <figure class="lp-media-figure lp-ratio-4x3">
                <img
                  :key="activeProp.src"
                  :src="activeProp.src"
                  :alt="activeProp.label"
                >
                <figcaption>{{ activeProp.caption }}</figcaption>
              </figure>
            </div>

            <div class="lp-editorial-copy">
              <h2>关键道具跨格连贯，遮挡自然不穿帮</h2>
              <p>
                将银杏大道、复古相机等核心场景与道具绑定到分镜列表。正面特写自动带入原物外观，背影或遮挡镜头可显式关闭道具提示。
              </p>
              <button type="button" class="lp-btn lp-btn-primary" @click="goStudio('storyboard')">
                <span>打开分镜脚本台</span>
                <ArrowRight :size="16" :stroke-width="2.1" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>
          </div>

          <hr class="lp-divider">

          <!-- Row B: Workspace & Reading Proof -->
          <div class="lp-studio-showcase">
            <div class="lp-studio-header">
              <div>
                <h2>独立文字层改字不重绘，一键导出高清成片</h2>
                <p>
                  对白、旁白与音效留在画面之外的独立文字层，任意改字或切换条漫与翻页版式都不重画底图，直接导出高清 PNG、多页 PDF 与完整项目备份包。
                </p>
              </div>
              <button type="button" class="lp-btn lp-btn-primary" @click="goStudio('reader')">
                <span>体验沉浸阅读与导出</span>
                <ArrowRight :size="16" :stroke-width="2.1" class="lp-btn-arrow" aria-hidden="true" />
              </button>
            </div>

            <div class="lp-underline-tabs" role="tablist" aria-label="浏览工作台核心界面">
              <button
                v-for="tab in studioFrameTabs"
                :key="tab.id"
                type="button"
                role="tab"
                class="lp-underline-tab"
                :class="{ active: activeStudioTabId === tab.id }"
                :aria-selected="activeStudioTabId === tab.id"
                @click="activeStudioTabId = tab.id"
              >
                {{ tab.label }}
              </button>
            </div>

            <figure class="lp-studio-frame">
              <div class="lp-studio-viewport" @click="goStudio(activeStudioTab.step)">
                <img
                  :key="activeStudioTab.src"
                  :src="activeStudioTab.src"
                  :alt="activeStudioTab.label"
                >
              </div>
              <figcaption>{{ activeStudioTab.subtitle }}</figcaption>
            </figure>
          </div>
        </div>
      </section>

      <!-- 5. Curated Real Gallery Strip -->
      <section id="gallery" class="lp-stone-band">
        <div class="lp-container">
          <div class="lp-section-intro">
            <h2>真实生成的八格成片</h2>
            <p>全部成片由映想漫画真实引擎输出，点击任意画页可放大查看细节并复用同款画风。</p>
          </div>

          <div class="lp-gallery-grid">
            <button
              v-for="card in galleryPrints"
              :key="card.id"
              type="button"
              class="lp-gallery-item"
              @click="openLightbox(card)"
            >
              <div class="lp-gallery-thumb">
                <img :src="card.src" :alt="card.title" loading="lazy" decoding="async">
              </div>
              <div class="lp-gallery-meta">
                <strong>{{ card.title }}</strong>
                <span>{{ card.styleName }}</span>
              </div>
            </button>
          </div>
        </div>
      </section>

      <!-- 6. Minimal Editorial FAQ -->
      <section id="faq" class="lp-white-band">
        <div class="lp-container">
          <div class="lp-faq-layout">
            <div class="lp-faq-aside">
              <h2>常见问题</h2>
              <p>关于角色一致性、独立文字层、高清导出与云端数据安全。</p>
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
                <div v-show="openFaq === idx" class="lp-faq-answer">
                  <p>{{ item.a }}</p>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- 7. Monumental Closing Sumi Ink Band -->
      <section class="lp-closing-band">
        <div class="lp-container lp-closing-inner">
          <h2>现在开始画你的第一话</h2>
          <p>无需绘画基础，打开浏览器即可编排角色四视图、八格分镜与高清成片。</p>
          <button type="button" class="lp-btn lp-btn-primary lp-hero-cta" @click="goStudio()">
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
