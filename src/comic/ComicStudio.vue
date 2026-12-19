<script setup lang="ts">
import { panelArtIndex, styleOptions, type StylePreset } from './draft.ts';
import { applyReadingPreset, currentReadingPreset, readingPresets, type ReadingPreset } from './reading.ts';
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, provide, ref, watch } from 'vue';
import { toast } from 'vue-sonner';
import { useComicWorkspace, workflow, type WorkspaceView } from './useComicWorkspace.ts';
import AssetTile from './components/AssetTile.vue';
import CharacterEditor from './components/CharacterEditor.vue';
import DashboardHub from './components/DashboardHub.vue';
import LiveStoryboard from './components/LiveStoryboard.vue';
import StoryboardEditor from './components/StoryboardEditor.vue';
import StoryEditor from './components/StoryEditor.vue';
import ReaderPreview from './components/ReaderPreview.vue';
import ReadingSettings from './components/ReadingSettings.vue';
import ComicExportDialog from './components/ComicExportDialog.vue';
import Icon from './components/WorkbenchIcon.vue';
import './workbench.css';
import AccountMenu from '../auth/AccountMenu.vue';
import { useAuth } from '../auth/context.ts';
import { projectActionsKey } from '../projects/context.ts';

const props = defineProps<{ accountId?: string }>();
const auth = useAuth();
const {
  projects, saving, saveLabel, error, hasLocalDraft, importLocalDraft, openProject, refreshProjects,
  draft, dirty, unsavedEdits, storageWarning, message, selected, selectedIndex,
  characterId, characterIndex, character, warnings,
  modal, pending, view, step, current, currentIndex, navigate, save, ask, confirmAction, exportDraft, exportOriginal,
  exportBackupZip, importBackupZip, deleteSavedProject, deleteCharacterReferences, deleteAnchor,
  selectPanel, selectCharacter, reorder, toggleCast,
} = useComicWorkspace(props.accountId, auth);

provide(projectActionsKey, { deleteCharacterReferences, deleteAnchor });

const workspace = ref<HTMLElement | null>(null);
const navRoot = ref<HTMLElement | null>(null);
const accountMenu = ref<InstanceType<typeof AccountMenu> | null>(null);
const libraryQuery = ref('');
const rightMode = ref<'panels' | 'scenes'>('panels');
const mobilePreview = ref(false);
const mobileMenuOpen = ref(false);
const openDropdown = ref<'create' | 'library' | null>(null);
const query = ref('');
const queryOpen = ref(false);
const searchInput = ref<HTMLInputElement | null>(null);
const utility = ref<HTMLDialogElement | null>(null);
const exportDialog = ref<InstanceType<typeof ComicExportDialog> | null>(null);
const utilityKind = ref<'project' | 'settings' | 'help' | 'reference'>('help');
const referenceIndex = ref(0);
const mobileSearch = ref(false);
const activeSearchIdx = ref(0);
const readerFullscreen = ref(false);

const VIEW_ORDER: Record<WorkspaceView, number> = {
  home: 0,
  story: 1,
  characters: 2,
  storyboard: 3,
  reader: 4,
};
const shellSlideDir = ref<'af-shell-next' | 'af-shell-prev'>('af-shell-next');
const editorSlideDir = ref<'af-editor-next' | 'af-editor-prev'>('af-editor-next');

const visiblePanels = computed(() =>
  draft.value.panels.filter(p => `${p.narrative} ${p.action} ${p.scene}`.includes(libraryQuery.value.trim())),
);

const searchResults = computed(() => {
  const term = query.value.trim().toLocaleLowerCase();
  const quickCommands = [
    { id: 'cmd-home', type: '跳转', title: '工作台首页（创作大厅）', text: '首页 创作大厅 dashboard home', action: () => go('home') },
    { id: 'cmd-story', type: '流程', title: '构思与大纲', text: '构思 大纲 故事 story', action: () => go('story') },
    { id: 'cmd-chars', type: '流程', title: '角色设定与四视图', text: '角色 四视图 设定 characters', action: () => go('characters') },
    { id: 'cmd-board', type: '流程', title: '分镜脚本与出图', text: '分镜 脚本 出图 storyboard', action: () => go('storyboard') },
    { id: 'cmd-reader', type: '流程', title: '沉浸阅读预览', text: '阅读 预览 条漫 页漫 reader', action: () => go('reader') },
    { id: 'cmd-export', type: '操作', title: '导出高清 PNG / PDF', text: '导出 下载 png pdf export', action: () => openPngExport() },
  ];
  const characterItems = draft.value.characters.map(c => ({
    id: c.id,
    type: '角色',
    title: c.name || '未命名角色',
    text: `${c.name} ${c.appearance} ${c.traits}`,
    action: () => openCharacter(c.id),
  }));
  const panelItems = draft.value.panels.map((p, i) => ({
    id: p.id,
    type: `第 ${String(i + 1).padStart(2, '0')} 格`,
    title: p.narrative || '待补充叙事',
    text: `第${i + 1}格 0${i + 1} ${p.narrative} ${p.action} ${p.scene} ${p.dialogues.map(d => d.text).join(' ')}`,
    action: () => openPanel(p.id),
  }));

  if (!term) {
    return [...quickCommands.slice(0, 5), ...characterItems];
  }
  return [...quickCommands, ...characterItems, ...panelItems]
    .filter(result => result.text.toLocaleLowerCase().includes(term) || result.title.toLocaleLowerCase().includes(term))
    .slice(0, 9);
});

watch(query, () => {
  activeSearchIdx.value = 0;
});

function moveSearchCursor(delta: number) {
  const count = searchResults.value.length;
  if (!count) return;
  activeSearchIdx.value = (activeSearchIdx.value + delta + count) % count;
}

function submitSearchSelection() {
  const picked = searchResults.value[activeSearchIdx.value] ?? searchResults.value[0];
  if (picked) chooseResult(picked);
}

const isCreateActive = computed(() => view.value === 'story' || view.value === 'storyboard' || view.value === 'reader');
const isLibraryActive = computed(() => view.value === 'characters');
const activeStyleName = computed(() =>
  (styleOptions.find(s => s.id === draft.value.stylePreset)?.name ?? '3D 半写实二次元').replace(/\s*·\s*/g, ' '),
);
const activeReadingName = computed(
  () => readingPresets.find(r => r.id === currentReadingPreset(draft.value))?.name ?? '国漫彩页',
);
const shortSavedTime = computed(() => {
  const date = new Date(draft.value.updatedAt);
  if (Number.isNaN(date.getTime())) return '刚刚';
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
});

function go(target: WorkspaceView) {
  openDropdown.value = null;
  mobileMenuOpen.value = false;
  navigate(target);
}

function goLanding() {
  openDropdown.value = null;
  mobileMenuOpen.value = false;
  window.location.hash = '#top';
}

function toggleDropdown(name: 'create' | 'library') {
  openDropdown.value = openDropdown.value === name ? null : name;
}

function openPanel(id: string) {
  mobilePreview.value = false;
  openDropdown.value = null;
  selectPanel(id);
}

function openCharacter(id: string) {
  mobilePreview.value = false;
  openDropdown.value = null;
  selectCharacter(id);
}

function showUtility(kind: typeof utilityKind.value) {
  openDropdown.value = null;
  mobileMenuOpen.value = false;
  utilityKind.value = kind;
  utility.value?.showModal();
  if (kind === 'project' && projects?.initialized && !projects.busy) void refreshProjects?.();
}

function openPngExport(preset?: ReadingPreset) {
  openDropdown.value = null;
  mobileMenuOpen.value = false;
  closeUtility();
  exportDialog.value?.open(preset);
}

async function chooseProject(id: string) {
  if (await openProject(id)) {
    closeUtility();
    if (view.value === 'home') navigate('storyboard');
  }
}

async function onImportBackup(event: Event) {
  const input = event.currentTarget as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  if (await importBackupZip(file)) closeUtility();
}

function showReference(index: number) {
  referenceIndex.value = index;
  showUtility('reference');
}

function openScenes() {
  openDropdown.value = null;
  mobileMenuOpen.value = false;
  if (view.value === 'home' || view.value === 'reader') navigate('storyboard');
  rightMode.value = 'scenes';
  nextTick(() => { mobilePreview.value = true; });
}

function applyHubStyle(payload: { stylePreset: StylePreset; readingPreset: ReadingPreset }) {
  draft.value.stylePreset = payload.stylePreset;
  applyReadingPreset(draft.value, payload.readingPreset);
  const styleName = styleOptions.find(s => s.id === payload.stylePreset)?.name ?? '';
  toast.success(`已切换画风：${styleName}`, { id: 'style-preset' });
  navigate('story');
}

function chooseResult(result: typeof searchResults.value[number]) {
  result.action();
  queryOpen.value = false;
  query.value = '';
  mobileSearch.value = false;
}

function closeUtility() {
  utility.value?.close();
}

function openAuthModal() {
  mobileMenuOpen.value = false;
  accountMenu.value?.open();
}

watch(view, (next, prev) => {
  const nextRank = VIEW_ORDER[next] ?? 0;
  const prevRank = VIEW_ORDER[prev] ?? 0;
  if (nextRank !== prevRank) {
    const forward = nextRank > prevRank;
    shellSlideDir.value = forward ? 'af-shell-next' : 'af-shell-prev';
    editorSlideDir.value = forward ? 'af-editor-next' : 'af-editor-prev';
  }
  libraryQuery.value = '';
  mobilePreview.value = false;
  openDropdown.value = null;
  mobileMenuOpen.value = false;
  if (next !== 'reader') readerFullscreen.value = false;
});

watch(characterIndex, (next, prev) => {
  if (next !== prev) {
    editorSlideDir.value = next > prev ? 'af-editor-next' : 'af-editor-prev';
  }
});

watch(selectedIndex, (next, prev) => {
  if (next !== prev) {
    editorSlideDir.value = next > prev ? 'af-editor-next' : 'af-editor-prev';
  }
});

watch(message, value => {
  if (!value) return;
  toast.success(value, { id: 'workspace-notice' });
  queueMicrotask(() => {
    if (message.value === value) message.value = '';
  });
}, { immediate: true });

let active = true;
onActivated(() => { active = true; });
onDeactivated(() => { active = false; });

function keySearch(event: KeyboardEvent) {
  if (active && (event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault();
    mobileSearch.value = true;
    queryOpen.value = true;
    setTimeout(() => searchInput.value?.focus(), 0);
  }
  if (event.key === 'Escape') {
    openDropdown.value = null;
    queryOpen.value = false;
    mobileSearch.value = false;
    mobileMenuOpen.value = false;
    readerFullscreen.value = false;
  }
}

function onDocPointerDown(event: PointerEvent) {
  if (navRoot.value && event.target instanceof Node && !navRoot.value.contains(event.target)) {
    openDropdown.value = null;
    queryOpen.value = false;
  }
}

onMounted(() => {
  window.addEventListener('keydown', keySearch);
  document.addEventListener('pointerdown', onDocPointerDown);
});
onBeforeUnmount(() => {
  window.removeEventListener('keydown', keySearch);
  document.removeEventListener('pointerdown', onDocPointerDown);
});
</script>

<template>
  <div
    class="comic-app workbench-app"
    :class="{
      'is-hub-view': view === 'home',
      'reader-workspace': view === 'reader',
      'is-reader-fullscreen': view === 'reader' && readerFullscreen,
    }"
  >
    <a class="skip-link" href="#comic-main" @click.prevent="workspace?.focus()">跳到主要内容</a>

    <!-- Anifusion-style Pure White 64px Global Top Navigation (No Dark Sidebar) -->
    <header ref="navRoot" class="af-topbar">
      <div class="af-topbar-inner">
        <a class="af-brand" href="#top" aria-label="返回映想漫画官网首页" title="返回官网首页" @click.prevent="goLanding">
          <img src="/assets/brand/cat-muse-logo.png" alt="映想漫画">
          <span>映想漫画</span>
        </a>

        <nav class="af-nav" aria-label="主导航">
          <a
            href="#dashboard"
            class="af-nav-item"
            :class="{ active: view === 'home' }"
            :aria-current="view === 'home' ? 'page' : undefined"
            @click.prevent="go('home')"
          >
            <Icon name="home" :size="16" />
            <span>首页</span>
          </a>

          <div class="af-nav-group">
            <button
              type="button"
              class="af-nav-item"
              :class="{ active: isCreateActive, open: openDropdown === 'create' }"
              :aria-expanded="openDropdown === 'create'"
              @click="toggleDropdown('create')"
            >
              <Icon name="pen" :size="16" />
              <span>创作</span>
              <Icon name="down" :size="13" class="af-caret" />
            </button>
            <Transition name="af-pop">
              <div v-if="openDropdown === 'create'" class="af-dropdown" role="menu">
                <button type="button" role="menuitem" @click="openDropdown = null; ask('reset')">
                  <Icon name="plus" :size="15" />
                  <span>新建漫画作品</span>
                </button>
                <div class="af-dd-divider" />
                <button type="button" role="menuitem" :class="{ active: view === 'story' }" @click="go('story')">
                  <Icon name="note" :size="15" />
                  <span>构思与大纲</span>
                </button>
                <button type="button" role="menuitem" :class="{ active: view === 'storyboard' }" @click="go('storyboard')">
                  <Icon name="panels" :size="15" />
                  <span>分镜脚本</span>
                </button>
                <button type="button" role="menuitem" :class="{ active: view === 'reader' }" @click="go('reader')">
                  <Icon name="book" :size="15" />
                  <span>阅读预览</span>
                </button>
              </div>
            </Transition>
          </div>

          <div class="af-nav-group">
            <button
              type="button"
              class="af-nav-item"
              :class="{ active: isLibraryActive, open: openDropdown === 'library' }"
              :aria-expanded="openDropdown === 'library'"
              @click="toggleDropdown('library')"
            >
              <Icon name="layers" :size="16" />
              <span>资产库</span>
              <Icon name="down" :size="13" class="af-caret" />
            </button>
            <Transition name="af-pop">
              <div v-if="openDropdown === 'library'" class="af-dropdown" role="menu">
                <button type="button" role="menuitem" :class="{ active: view === 'characters' }" @click="go('characters')">
                  <Icon name="people" :size="15" />
                  <span>角色设定与四视图</span>
                </button>
                <button type="button" role="menuitem" @click="openScenes">
                  <Icon name="scene" :size="15" />
                  <span>场景与道具索引</span>
                </button>
                <button type="button" role="menuitem" @click="showUtility('settings')">
                  <Icon name="palette" :size="15" />
                  <span>画风与阅读预设</span>
                </button>
              </div>
            </Transition>
          </div>

          <button type="button" class="af-nav-item" @click="showUtility('project')">
            <Icon name="folder" :size="16" />
            <span>我的作品</span>
          </button>

          <button type="button" class="af-nav-item" @click="showUtility('help')">
            <Icon name="help" :size="16" />
            <span>帮助</span>
          </button>
        </nav>

        <div class="af-topbar-right">
          <div class="global-project-search" :class="{ 'mobile-search-open': mobileSearch }">
            <Icon name="search" :size="16" />
            <input
              ref="searchInput"
              v-model="query"
              type="search"
              placeholder="搜索或快捷跳转"
              aria-label="搜索项目内容"
              :aria-expanded="queryOpen"
              @focus="queryOpen = true; activeSearchIdx = 0"
              @keydown.down.prevent="queryOpen = true; moveSearchCursor(1)"
              @keydown.up.prevent="queryOpen = true; moveSearchCursor(-1)"
              @keydown.enter.prevent="submitSearchSelection"
              @keydown.esc="queryOpen = false; mobileSearch = false"
            >
            <kbd>⌘K</kbd>
            <button v-if="mobileSearch" class="mobile-search-close" aria-label="关闭搜索" @click="mobileSearch = false; queryOpen = false">
              <Icon name="close" :size="16" />
            </button>
            <Transition name="af-pop">
              <div v-if="queryOpen" class="project-search-results" role="listbox" aria-label="项目搜索结果">
                <div class="project-search-caption">
                  {{ query.trim() ? '匹配结果' : '快捷跳转（↑↓ 选择，回车直达）' }}
                </div>
                <button
                  v-for="(result, rIdx) in searchResults"
                  :key="result.id"
                  type="button"
                  role="option"
                  :aria-selected="activeSearchIdx === rIdx"
                  :class="{ highlighted: activeSearchIdx === rIdx }"
                  @mouseenter="activeSearchIdx = rIdx"
                  @click="chooseResult(result)"
                >
                  <span>{{ result.type }}</span>
                  <strong>{{ result.title || '未命名' }}</strong>
                  <Icon name="chevron" :size="14" />
                </button>
                <p v-if="!searchResults.length">没有找到相关角色或分镜。</p>
              </div>
            </Transition>
          </div>

          <button
            type="button"
            class="af-icon-btn mobile-search-trigger"
            aria-label="搜索项目"
            @click="mobileSearch = true; queryOpen = true; nextTick(() => searchInput?.focus())"
          >
            <Icon name="search" :size="18" />
          </button>

          <button
            v-if="view !== 'home'"
            type="button"
            class="af-utility-btn af-save-btn"
            :class="{ dirty }"
            :disabled="saving || (!!projects && !projects.initialized)"
            :aria-label="accountId ? '保存漫画项目' : '保存草稿'"
            @click="save"
          >
            <Icon name="save" :size="15" />
            <span class="af-utility-label">{{ saving ? '保存中…' : '保存' }}</span>
          </button>

          <button
            v-if="view !== 'home'"
            type="button"
            class="af-utility-btn af-export-btn"
            aria-label="导出成片"
            @click="openPngExport()"
          >
            <Icon name="download" :size="15" />
            <span>导出</span>
          </button>

          <button
            type="button"
            class="af-icon-btn af-help-circle"
            aria-label="使用说明"
            @click="showUtility('help')"
          >
            <Icon name="help" :size="18" />
          </button>

          <AccountMenu ref="accountMenu" :has-unsaved-changes="unsavedEdits" />

          <button
            type="button"
            class="af-icon-btn af-mobile-menu-btn"
            :aria-expanded="mobileMenuOpen"
            aria-label="打开菜单"
            @click="mobileMenuOpen = !mobileMenuOpen"
          >
            <Icon :name="mobileMenuOpen ? 'close' : 'menu'" :size="19" />
          </button>
        </div>
      </div>
    </header>

    <!-- Mobile Navigation Drawer -->
    <Transition name="af-backdrop">
      <div v-if="mobileMenuOpen" class="af-mobile-backdrop" aria-hidden="true" @click="mobileMenuOpen = false" />
    </Transition>
    <Transition name="af-drawer">
      <div v-if="mobileMenuOpen" class="af-mobile-drawer" role="navigation" aria-label="移动端导航">
        <button type="button" :class="{ active: view === 'home' }" @click="go('home')"><Icon name="home" :size="17" />工作台首页</button>
        <button type="button" :class="{ active: view === 'story' }" @click="go('story')"><Icon name="note" :size="17" />01 构思与大纲</button>
        <button type="button" :class="{ active: view === 'characters' }" @click="go('characters')"><Icon name="people" :size="17" />02 角色设定</button>
        <button type="button" :class="{ active: view === 'storyboard' }" @click="go('storyboard')"><Icon name="panels" :size="17" />03 分镜脚本</button>
        <button type="button" :class="{ active: view === 'reader' }" @click="go('reader')"><Icon name="book" :size="17" />04 阅读预览</button>
        <div class="af-mobile-drawer-divider" />
        <button type="button" @click="showUtility('project')"><Icon name="folder" :size="17" />我的作品与保存</button>
        <button type="button" @click="openPngExport()"><Icon name="download" :size="17" />导出漫画 PNG / PDF</button>
        <button type="button" @click="showUtility('settings')"><Icon name="palette" :size="17" />画风与阅读设置</button>
        <button type="button" @click="showUtility('help')"><Icon name="help" :size="17" />创作指南</button>
        <button type="button" @click="goLanding"><Icon name="arrowLeft" :size="17" />返回官网预览页</button>
      </div>
    </Transition>

    <!-- Storage / Connection Alerts -->
    <div v-if="error" class="wb-storage-warning" role="alert">
      <Icon name="help" :size="16" />
      <span>{{ error }}</span>
      <button v-if="!accountId" @click="exportOriginal">备份原记录</button>
      <button @click="exportDraft">下载当前草稿</button>
      <button @click="ask('reload')">重新读取</button>
    </div>
    <p v-if="projects && !projects.initialized && view !== 'home'" class="project-connection" role="status">
      {{ projects.busy ? '正在打开账号中的漫画…' : '项目尚未连接，当前内容未改动。' }}
      <button v-if="!projects.busy" @click="ask('reload')">重试连接</button>
    </p>

    <Transition :name="shellSlideDir" mode="out-in">
      <!-- View 0: Anifusion-Style Dashboard Hub -->
      <main v-if="view === 'home'" key="shell-home" id="comic-main" ref="workspace" tabindex="-1" class="af-hub-main">
        <DashboardHub
          :draft="draft"
          :dirty="dirty"
          :save-label="saveLabel"
          :signed-in="!!auth.state.user"
          :username="auth.state.user?.username"
          :saved-projects="projects?.projects"
          @navigate="go"
          @create="ask('reset')"
          @open-projects="showUtility('project')"
          @open-settings="showUtility('settings')"
          @open-export="openPngExport()"
          @open-help="showUtility('help')"
          @export-json="exportDraft"
          @open-auth="openAuthModal"
          @open-project="chooseProject"
          @apply-style="applyHubStyle"
        />
      </main>

      <!-- View 4: Anifusion-Style 3-Zone Light Comic Reader -->
      <main v-else-if="view === 'reader'" key="shell-reader" id="comic-main" ref="workspace" tabindex="-1" class="af-reader-main">
        <ReaderPreview
          class="full-reader"
          :draft="draft"
          :warnings="warnings"
          :saving="saving"
          :save-label="saveLabel"
          :fullscreen="readerFullscreen"
          @edit="openPanel"
          @save="save"
          @settings="showUtility('settings')"
          @export="exportDraft"
          @export-png="openPngExport"
          @toggle-fullscreen="readerFullscreen = !readerFullscreen"
        />
      </main>

      <!-- Views 1–3: Clean Light Workspace Stage (No Dark Sidebar, Gliding Secondary Pill Sub-Header) -->
      <div v-else key="shell-workspace" class="af-workspace-shell">
        <div class="af-subheader">
          <div class="af-subheader-inner">
            <nav
              class="af-step-pills"
              aria-label="创作流程切换"
              :style="{ '--step-count': workflow.length, '--step-idx': Math.max(0, currentIndex) }"
            >
              <span class="af-step-glider" aria-hidden="true" />
              <a
                v-for="item in workflow"
                :key="item.id"
                :href="`#comic/${item.id}`"
                :aria-current="step === item.id ? 'step' : undefined"
                :class="['af-step-pill', { active: step === item.id }]"
                @click.prevent="go(item.id)"
              >
                <Icon :name="item.icon" :size="15" />
                <span>{{ item.name }}</span>
              </a>
            </nav>

            <div class="af-subheader-right">
              <button type="button" class="project-switcher" aria-label="查看与修改项目" @click="showUtility('project')">
                <Icon name="folder" :size="15" />
                <strong>《{{ draft.title || '未命名漫画' }}》</strong>
                <Icon name="down" :size="13" />
              </button>

              <button type="button" class="af-sub-btn" aria-label="画面与阅读设置" @click="showUtility('settings')">
                <Icon name="sliders" :size="15" />
                <span>画风设置</span>
              </button>

              <button
                type="button"
                class="mobile-preview-toggle"
                :aria-expanded="mobilePreview"
                @click="mobilePreview = !mobilePreview"
              >
                <Icon :name="mobilePreview ? 'close' : 'panels'" :size="15" />
                <span>{{ mobilePreview ? '返回编辑' : '分镜预览' }}</span>
              </button>
            </div>
          </div>
        </div>

        <main
          :inert="!!projects && (!projects.initialized || projects.busy)"
          id="comic-main"
          ref="workspace"
          tabindex="-1"
          :class="[
            'workbench-grid',
            `view-${step}`,
            { 'show-live-preview': mobilePreview },
          ]"
        >
          <!-- Panel List Rail ONLY on Storyboard View (Story & Characters get full wide breathing room!) -->
          <aside v-if="step === 'storyboard'" class="asset-library" aria-label="分镜列表">
            <div class="library-heading">
              <h2>分镜列表</h2>
              <span>{{ draft.panels.length }} 格</span>
            </div>
            <div class="library-search">
              <Icon name="search" :size="14" />
              <input v-model="libraryQuery" aria-label="搜索分镜" placeholder="筛选分镜…">
            </div>
            <div class="library-panel-list">
              <div
                v-for="panel in visiblePanels"
                :key="panel.id"
                :class="['library-panel-row', { selected: selected.id === panel.id }]"
              >
                <button
                  class="library-panel-select"
                  :aria-pressed="selected.id === panel.id"
                  :aria-label="`选择第 ${draft.panels.indexOf(panel) + 1} 格：${panel.narrative}`"
                  @click="openPanel(panel.id)"
                >
                  <AssetTile
                    :preset="draft.samplePreset"
                    :generated="panel.generatedImage"
                    :index="panelArtIndex(panel)"
                    :label="panel.narrative"
                  />
                  <span>
                    <strong>{{ String(draft.panels.indexOf(panel) + 1).padStart(2, '0') }} {{ panel.narrative }}</strong>
                    <small>{{ panel.emotion }}</small>
                  </span>
                </button>
                <div class="library-panel-reorder">
                  <button :disabled="draft.panels.indexOf(panel) === 0" :aria-label="`上移第 ${draft.panels.indexOf(panel) + 1} 格`" @click="reorder(panel, -1)">
                    <Icon name="up" :size="13" />
                  </button>
                  <button :disabled="draft.panels.indexOf(panel) === 7" :aria-label="`下移第 ${draft.panels.indexOf(panel) + 1} 格`" @click="reorder(panel, 1)">
                    <Icon name="arrowDown" :size="13" />
                  </button>
                </div>
              </div>
              <p v-if="!visiblePanels.length" class="empty-state">没有匹配的分镜。</p>
            </div>
          </aside>

          <!-- Primary Center Editor Column with Directional Spatial Transition -->
          <div class="editor-column">
            <Transition :name="editorSlideDir" mode="out-in">
              <CharacterEditor
                v-if="step === 'characters'"
                :key="`char-${character.id}`"
                :character="character"
                :index="characterIndex"
                :draft="draft"
                :project-saved="projects?.id === draft.id"
                @select-character="openCharacter"
                @select-panel="openPanel"
                @reference="showReference"
                @next="go('storyboard')"
              />
              <StoryEditor
                v-else-if="step === 'story'"
                key="story-editor"
                :draft="draft"
                @next="go('characters')"
                @planned="openPanel"
                @select-panel="openPanel"
              />
              <StoryboardEditor
                v-else
                :key="`panel-${selected.id}`"
                :draft="draft"
                :panel="selected"
                :index="selectedIndex"
                @cast="toggleCast"
                @reorder="reorder(selected, $event)"
                @select-panel="openPanel"
                @reader="go('reader')"
              />
            </Transition>
          </div>

          <!-- Right Live Storyboard & Scene Preview Rail -->
          <LiveStoryboard
            :draft="draft"
            :character-id="characterId"
            :mode="rightMode"
            @mode="rightMode = $event"
            @select="openPanel"
            @settings="showUtility('settings')"
            @reader="go('reader')"
          />
        </main>
      </div>
    </Transition>

    <!-- Confirmation Dialog -->
    <dialog ref="modal" class="workbench-dialog confirm-dialog" aria-labelledby="draft-confirm-title" @click.self="modal?.close()">
      <div class="dialog-head">
        <h2 id="draft-confirm-title">{{ pending === 'reset' ? '新建漫画草稿？' : pending === 'reload' ? '重新读取草稿？' : '替换原记录？' }}</h2>
        <button type="button" class="dialog-close" aria-label="关闭确认" @click="modal?.close()"><Icon name="close" :size="16" /></button>
      </div>
      <div class="dialog-body">
        <p class="dialog-lead">
          {{
            pending === 'reset'
              ? accountId
                ? '新建将关闭当前未保存的修改；账号中已有项目会完整保留。'
                : '页面中未保存的修改会被替换。原本已保存的记录将保留，直到你再次点击保存。'
              : pending === 'reload'
                ? '重新读取会替换页面中未保存的内容，建议先下载备份。'
                : '原记录无法识别，确认后会用当前草稿替换它。请先下载原记录备份。'
          }}
        </p>
      </div>
      <div class="dialog-footer">
        <div class="dialog-footer-actions">
          <button type="button" class="wb-button dialog-ghost-btn" @click="modal?.close()">取消</button>
          <button type="button" class="wb-button primary" @click="confirmAction">
            {{ pending === 'reset' ? '新建样例草稿' : pending === 'reload' ? '重新读取' : '确认替换并保存' }}
          </button>
        </div>
      </div>
    </dialog>

    <!-- Utility Dialog (Projects / Settings / Help / Reference) -->
    <dialog
      ref="utility"
      :class="['workbench-dialog', `dialog-kind-${utilityKind}`, { 'reference-dialog': utilityKind === 'reference' }]"
      aria-labelledby="utility-title"
      @click.self="closeUtility"
    >
      <div class="dialog-head">
        <h2 id="utility-title">
          {{ { project: '我的作品与保存', settings: '画风与阅读设置', help: '创作指南', reference: '预设造型参考' }[utilityKind] }}
        </h2>
        <button type="button" class="dialog-close" aria-label="关闭窗口" @click="closeUtility"><Icon name="close" :size="16" /></button>
      </div>

      <template v-if="utilityKind === 'project'">
        <div class="dialog-body project-dialog-body">
          <!-- Comic Cover + Editable Title + Compact Metadata -->
          <div class="project-hero-row">
            <div class="project-cover-frame" aria-hidden="true">
              <AssetTile
                :preset="draft.samplePreset"
                :generated="draft.panels[0]?.generatedImage"
                :index="panelArtIndex(draft.panels[0]!)"
                :label="draft.title || '当前漫画封面'"
              />
            </div>
            <div class="project-hero-info">
              <label class="project-title-field">
                <span class="sr-only">作品名字</span>
                <input
                  v-model="draft.title"
                  class="project-title-input"
                  :disabled="saving || (!!projects && !projects.initialized)"
                  maxlength="80"
                  placeholder="输入漫画标题…"
                >
                <Icon name="pen" :size="14" class="project-title-edit-icon" />
              </label>

              <p class="project-meta-summary">
                <span>{{ activeStyleName }}</span>
                <span class="meta-dot" aria-hidden="true">·</span>
                <span>{{ activeReadingName }}</span>
              </p>

              <p class="project-meta-counts">
                <span>{{ draft.characters.length }} 位角色</span>
                <span class="meta-dot" aria-hidden="true">·</span>
                <span>{{ draft.panels.length }} 格分镜</span>
                <span class="meta-dot" aria-hidden="true">·</span>
                <span>第 {{ draft.version }} 版</span>
              </p>

              <p class="project-sync-pill" :class="{ dirty }">
                <span>{{ dirty ? '未保存' : `已保存 ${shortSavedTime}` }}</span>
                <span class="meta-dot" aria-hidden="true">/</span>
                <span>{{ accountId ? '云端' : '本地草稿' }}</span>
              </p>
            </div>
          </div>

          <!-- Clean Hairline Action List -->
          <div class="dialog-action-list" role="group" aria-label="导出与备份">
            <button type="button" class="dialog-action-row" @click="openPngExport()">
              <Icon name="download" :size="16" class="dialog-action-glyph" />
              <strong>导出漫画 PNG / PDF</strong>
              <Icon name="chevron" :size="16" class="dialog-action-arrow" />
            </button>

            <button type="button" class="dialog-action-row" @click="exportDraft">
              <Icon name="note" :size="16" class="dialog-action-glyph" />
              <strong>下载 JSON 备份</strong>
              <Icon name="chevron" :size="16" class="dialog-action-arrow" />
            </button>

            <button
              v-if="projects"
              type="button"
              class="dialog-action-row"
              :disabled="saving || !projects.initialized || projects.id !== draft.id"
              @click="exportBackupZip"
            >
              <Icon name="folder" :size="16" class="dialog-action-glyph" />
              <strong>下载完整备份包（.zip）</strong>
              <Icon name="chevron" :size="16" class="dialog-action-arrow" />
            </button>
          </div>

          <!-- Cloud Account Projects (Signed-in only) -->
          <section v-if="projects" class="account-projects" aria-labelledby="account-projects-title">
            <div class="mini-section-heading">
              <h3 id="account-projects-title">账号中的作品</h3>
              <button type="button" class="dialog-link-btn" :disabled="saving" @click="refreshProjects?.()">刷新</button>
            </div>
            <p v-if="projects.error || storageWarning" class="account-error" role="alert">{{ projects.error || storageWarning }}</p>
            <p v-if="!projects.projects.length && projects.initialized" class="empty-state">还没有保存的漫画，点击下方保存或导入备份包即可。</p>
            <div v-for="item in projects.projects" :key="item.id" class="account-project-item">
              <button
                type="button"
                class="account-project-row"
                :disabled="saving"
                :aria-current="item.id === projects.id ? 'true' : undefined"
                @click="chooseProject(item.id)"
              >
                <Icon name="book" :size="17" />
                <span>
                  <strong>{{ item.title }}</strong>
                  <small>第 {{ item.version }} 版 · {{ new Date(item.updatedAt).toLocaleString('zh-CN') }}</small>
                </span>
                <span v-if="item.id === projects.id" class="project-active-tag">当前</span>
                <Icon v-else name="chevron" :size="15" />
              </button>
              <button
                type="button"
                class="account-project-delete"
                :disabled="saving"
                :aria-label="`删除项目《${item.title}》`"
                @click="deleteSavedProject(item.id, item.title)"
              >
                删除
              </button>
            </div>
            <div class="account-projects-tools">
              <button v-if="projects.nextCursor" type="button" class="wb-button dialog-compact-btn" :disabled="saving" @click="refreshProjects?.(true)">加载更多</button>
              <button type="button" class="wb-button dialog-compact-btn" :disabled="saving || !projects.initialized" @click="closeUtility(); ask('reset')">
                <Icon name="plus" :size="14" />
                <span>新建漫画</span>
              </button>
              <label class="wb-button dialog-compact-btn backup-import-trigger" :class="{ disabled: saving || !projects.initialized }">
                <Icon name="upload" :size="14" />
                <span>导入备份包（.zip）</span>
                <input type="file" accept=".zip,application/zip" :disabled="saving || !projects.initialized" @change="onImportBackup">
              </label>
              <button v-if="hasLocalDraft" type="button" class="wb-button dialog-compact-btn" :disabled="saving || !projects.initialized" @click="importLocalDraft">载入旧本地稿</button>
            </div>
          </section>
        </div>

        <div class="dialog-footer">
          <div class="dialog-footer-actions">
            <button type="button" class="wb-button dialog-ghost-btn" @click="closeUtility">关闭</button>
            <button
              type="button"
              class="wb-button primary"
              :disabled="saving || (!!projects && !projects.initialized)"
              @click="save"
            >
              <Icon name="save" :size="15" />
              <span>{{ saving ? '正在保存…' : '保存漫画' }}</span>
            </button>
          </div>
        </div>
      </template>

      <template v-else-if="utilityKind === 'settings'">
        <div class="dialog-body">
          <fieldset class="wb-style-options dialog-style-options">
            <legend>画风偏好</legend>
            <label v-for="style in styleOptions" :key="style.id" :class="{ selected: draft.stylePreset === style.id }">
              <input v-model="draft.stylePreset" type="radio" name="dialog-style" :value="style.id">
              <strong>{{ style.name }}</strong>
            </label>
          </fieldset>
          <ReadingSettings :draft="draft" />
        </div>
        <div class="dialog-footer">
          <div class="dialog-footer-actions">
            <button type="button" class="wb-button dialog-ghost-btn" @click="closeUtility">完成</button>
            <button type="button" class="wb-button primary" @click="closeUtility(); go('reader')">查看阅读稿</button>
          </div>
        </div>
      </template>

      <template v-else-if="utilityKind === 'reference'">
        <div class="dialog-body reference-dialog-body">
          <AssetTile :preset="draft.samplePreset" :index="referenceIndex" label="预先制作的角色造型样例" />
        </div>
      </template>

      <template v-else>
        <div class="dialog-body">
          <ol class="workbench-help">
            <li>
              <span class="help-step-num" aria-hidden="true">01</span>
              <div>
                <strong>构思与大纲</strong>
                <p>写下梗概，规划八格结构。</p>
              </div>
            </li>
            <li>
              <span class="help-step-num" aria-hidden="true">02</span>
              <div>
                <strong>角色设定与四视图</strong>
                <p>上传参考图并锁定角色版本。</p>
              </div>
            </li>
            <li>
              <span class="help-step-num" aria-hidden="true">03</span>
              <div>
                <strong>分镜脚本与出图</strong>
                <p>编排镜头与对白，逐格出图。</p>
              </div>
            </li>
            <li>
              <span class="help-step-num" aria-hidden="true">04</span>
              <div>
                <strong>沉浸阅读与导出</strong>
                <p>全屏预览，导出 PNG 或 PDF。</p>
              </div>
            </li>
          </ol>
        </div>
        <div class="dialog-footer">
          <div class="dialog-footer-actions">
            <button type="button" class="wb-button primary" @click="closeUtility">知道了</button>
          </div>
        </div>
      </template>
    </dialog>

    <ComicExportDialog ref="exportDialog" :draft="draft" @backup="exportDraft" />
  </div>
</template>
