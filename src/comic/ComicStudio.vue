<script setup lang="ts">
import { panelArtIndex } from './draft.ts';
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, provide, ref, watch } from 'vue';
import { styleOptions } from './draft.ts';
import { useComicWorkspace, workflow } from './useComicWorkspace.ts';
import AssetTile from './components/AssetTile.vue';
import CharacterEditor from './components/CharacterEditor.vue';
import LiveStoryboard from './components/LiveStoryboard.vue';
import StoryboardEditor from './components/StoryboardEditor.vue';
import StoryEditor from './components/StoryEditor.vue';
import ReaderPreview from './components/ReaderPreview.vue';
import ReadingSettings from './components/ReadingSettings.vue';
import ComicExportDialog from './components/ComicExportDialog.vue';
import Icon from './components/WorkbenchIcon.vue';
import type { ReadingPreset } from './reading.ts';
import './workbench.css';
import AccountMenu from '../auth/AccountMenu.vue';
import { useAuth } from '../auth/context.ts';
import { projectActionsKey } from '../projects/context.ts';

const props = defineProps<{ accountId?: string }>();
const auth = useAuth();
const { projects, saving, saveLabel, error, hasLocalDraft, importLocalDraft, openProject, refreshProjects, draft, dirty, unsavedEdits, storageWarning, message, selected, selectedIndex, characterId, characterIndex, character, warnings,
  modal, pending, step, current, navigate, save, ask, confirmAction, exportDraft, exportOriginal,
  exportBackupZip, importBackupZip, deleteSavedProject, deleteCharacterReferences, deleteAnchor,
  selectPanel, selectCharacter, reorder, toggleCast } = useComicWorkspace(props.accountId, auth);
provide(projectActionsKey, { deleteCharacterReferences, deleteAnchor });
const workspace = ref<HTMLElement | null>(null);
const libraryQuery = ref('');
const currentOnly = ref(false);
const rightMode = ref<'panels' | 'scenes'>('panels');
const mobilePreview = ref(false);
const query = ref('');
const queryOpen = ref(false);
const searchInput = ref<HTMLInputElement | null>(null);
const utility = ref<HTMLDialogElement | null>(null);
const exportDialog = ref<InstanceType<typeof ComicExportDialog> | null>(null);
const utilityKind = ref<'project' | 'settings' | 'help' | 'reference'>('help');
const referenceIndex = ref(0);
const mobileSearch = ref(false);
const visibleCharacters = computed(() => draft.value.characters.filter(c => (!currentOnly.value || c.id === characterId.value) && `${c.name} ${c.appearance} ${c.traits}`.includes(libraryQuery.value.trim())));
const visiblePanels = computed(() => draft.value.panels.filter(p => `${p.narrative} ${p.action} ${p.scene}`.includes(libraryQuery.value.trim())));
const appearances = computed(() => draft.value.panels.filter(p => p.characterIds.includes(characterId.value)).length);
const characterChecks = computed(() => [{ label: '姓名与身份', filled: !!character.value.name.trim() && !!character.value.details?.occupation.trim() }, { label: '外观设定', filled: !!character.value.appearance.trim() }, { label: '服装与辨识特征', filled: !!character.value.costume.trim() && !!character.value.traits.trim() }]);
const searchResults = computed(() => {
  const term = query.value.trim().toLocaleLowerCase();
  if (!term) return [];
  return [
    ...draft.value.characters.map(c => ({ id: c.id, type: '角色', title: c.name, text: `${c.name} ${c.appearance} ${c.traits}`, action: () => selectCharacter(c.id) })),
    ...draft.value.panels.map((p, i) => ({ id: p.id, type: `分镜 ${i + 1}`, title: p.narrative, text: `${p.narrative} ${p.action} ${p.scene} ${p.dialogues.map(d => d.text).join(' ')}`, action: () => openPanel(p.id) })),
  ].filter(result => result.text.toLocaleLowerCase().includes(term)).slice(0, 10);
});
function openPanel(id: string) { mobilePreview.value = false; selectPanel(id); }
function openCharacter(id: string) { mobilePreview.value = false; selectCharacter(id); }
function showUtility(kind: typeof utilityKind.value) { utilityKind.value = kind; utility.value?.showModal(); if (kind === 'project' && projects?.initialized && !projects.busy) void refreshProjects?.(); }
function openPngExport(preset?: ReadingPreset) { closeUtility(); exportDialog.value?.open(preset); }
async function chooseProject(id: string) { if (await openProject(id)) closeUtility(); }
async function onImportBackup(event: Event) {
  const input = event.currentTarget as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  if (await importBackupZip(file)) closeUtility();
}
function showReference(index: number) { referenceIndex.value = index; showUtility('reference'); }
function openScenes() {
  if (step.value === 'reader') navigate('characters');
  rightMode.value = 'scenes';
  nextTick(() => { mobilePreview.value = true; });
}
function chooseResult(result: typeof searchResults.value[number]) { result.action(); queryOpen.value = false; query.value = ''; mobileSearch.value = false; }
function closeUtility() { utility.value?.close(); }
watch(step, () => { libraryQuery.value = ''; mobilePreview.value = false; });
let toastTimer: ReturnType<typeof setTimeout>;
watch(message, value => { clearTimeout(toastTimer); if (value) toastTimer = setTimeout(() => { message.value = ''; }, 4500); });
let active = true;
onActivated(() => { active = true; }); onDeactivated(() => { active = false; });
function keySearch(event: KeyboardEvent) { if (active && (event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') { event.preventDefault(); mobileSearch.value = true; queryOpen.value = true; setTimeout(() => searchInput.value?.focus(), 0); } }
window.addEventListener('keydown', keySearch);
onBeforeUnmount(() => { clearTimeout(toastTimer); window.removeEventListener('keydown', keySearch); });
</script>

<template>
  <div class="comic-app workbench-app" :class="{ 'reader-workspace': step === 'reader' }">
    <a class="skip-link" href="#comic-main" @click.prevent="workspace?.focus()">跳到主要内容</a>
    <header class="workbench-header">
      <a class="workbench-brand" href="#home" title="返回映想漫画首页"><img src="/assets/brand/cat-muse-logo.png" alt="映想漫画：橘猫与古典雕像 Logo"><span>映想漫画<small>YINGXIANG COMICS</small></span></a>
      <button class="project-switcher" aria-label="查看与修改项目" @click="showUtility('project')"><Icon name="folder" :size="20" /><strong>《{{ draft.title || '未命名漫画' }}》</strong><Icon name="down" :size="14" /></button>
      <div class="header-draft-state"><span class="local-badge">{{ accountId ? '账号项目' : '本地草稿' }}</span><span :class="{ unsaved: dirty }"><Icon :name="dirty ? 'note' : 'check'" :size="13" />{{ dirty ? '有未保存修改' : '已保存' }}</span></div>
      <div class="global-project-search" :class="{ 'mobile-search-open': mobileSearch }"><Icon name="search" :size="18" /><input ref="searchInput" v-model="query" type="search" placeholder="搜索角色 / 分镜 / 内容" aria-label="搜索项目内容" :aria-expanded="queryOpen && !!query" @focus="queryOpen = true" @keydown.esc="queryOpen = false; mobileSearch = false"><kbd>⌘ K</kbd><button v-if="mobileSearch" class="mobile-search-close" aria-label="关闭搜索" @click="mobileSearch = false; queryOpen = false"><Icon name="close" :size="16" /></button><div v-if="queryOpen && query.trim()" class="project-search-results" aria-label="项目搜索结果"><button v-for="result in searchResults" :key="result.id" @click="chooseResult(result)"><span>{{ result.type }}</span><strong>{{ result.title || '未命名' }}</strong><Icon name="chevron" :size="14" /></button><p v-if="!searchResults.length">没有找到相关角色或分镜。</p></div></div>
      <AccountMenu :has-unsaved-changes="unsavedEdits" /><div class="header-tools"><button class="header-icon mobile-projects-trigger" aria-label="我的漫画" @click="showUtility('project')"><Icon name="folder" /></button><button class="header-icon mobile-search-trigger" aria-label="搜索项目" @click="mobileSearch = true; queryOpen = true"><Icon name="search" /></button><button class="header-icon header-help" aria-label="使用说明" @click="showUtility('help')"><Icon name="help" :size="21" /></button><button class="header-save" :disabled="saving || !!projects && !projects.initialized" :aria-label="accountId ? '保存漫画项目' : '保存草稿'" @click="save"><Icon name="save" :size="16" /><span>{{ saving ? '处理中…' : '保存' }}</span></button><button class="header-export" aria-label="导出草稿" @click="exportDraft"><Icon name="upload" :size="17" /><span>导出草稿</span></button></div>
    </header>

    <div class="workbench-body">
      <aside class="workbench-sidebar" aria-label="项目工作台导航"><button class="sidebar-workspace" aria-label="项目工作台" @click="showUtility('project')"><Icon name="home" /><span>项目工作台</span></button><button class="side-nav-item" aria-label="项目概览" @click="showUtility('project')"><Icon name="panels" :size="17" /><span>项目概览</span></button><div class="side-nav-heading">创作流程<Icon name="down" :size="13" /></div><nav aria-label="漫画创作步骤"><a v-for="(item, i) in workflow" :key="item.id" :href="`#comic/${item.id}`" :aria-current="step === item.id ? 'step' : undefined" :class="['side-step', { active: step === item.id }]" @click.prevent="navigate(item.id)"><span>{{ String(i + 1).padStart(2, '0') }}</span>{{ item.name }}</a></nav><div class="side-nav-heading divider-heading">资源与管理<Icon name="down" :size="13" /></div><button class="side-nav-item" aria-label="角色库" @click="navigate('characters')"><Icon name="people" :size="17" /><span>角色库</span><small>2</small></button><button class="side-nav-item" aria-label="场景索引" @click="openScenes"><Icon name="scene" :size="17" /><span>场景索引</span></button><button class="side-nav-item" aria-label="分镜脚本" @click="navigate('storyboard')"><Icon name="layers" :size="17" /><span>分镜脚本</span><small>8</small></button><div class="side-nav-heading divider-heading">制作与交付<Icon name="down" :size="13" /></div><button class="side-nav-item" aria-label="保存信息" @click="showUtility('project')"><Icon name="history" :size="17" /><span>保存信息</span></button><button class="side-nav-item" aria-label="导出漫画 PNG" @click="openPngExport()"><Icon name="upload" :size="17" /><span>导出漫画 PNG</span></button><button class="side-nav-item" aria-label="草稿备份" @click="exportDraft"><Icon name="note" :size="17" /><span>草稿备份</span></button><button class="side-nav-item" aria-label="使用说明" @click="showUtility('help')"><Icon name="book" :size="17" /><span>使用说明</span></button><div class="sidebar-project-info"><div><span class="orange-dot" /><strong>{{ auth.state.user ? `${auth.state.user.username} 的空间` : '访客创作空间' }}</strong></div><p>1 篇故事 · 2 位角色 · 8 格分镜</p><small>{{ accountId ? '项目保存在本机账号数据库' : '访客草稿保存在当前浏览器' }}</small></div></aside>

      <div class="workbench-stage">
        <div class="workflow-toolbar"><strong>创作流程</strong><nav aria-label="创作流程快捷导航"><template v-for="(item, i) in workflow" :key="item.id"><a :href="`#comic/${item.id}`" :class="{ active: step === item.id }" @click.prevent="navigate(item.id)"><span>{{ String(i + 1).padStart(2, '0') }}</span>{{ item.name }}</a><Icon v-if="i < workflow.length - 1" name="chevron" :size="12" /></template></nav><div class="workflow-tools"><button @click="showUtility('help')"><Icon name="book" :size="15" /><span>使用说明</span></button><button @click="showUtility('settings')"><Icon name="settings" :size="15" /><span>画面设置</span></button></div><button v-if="step !== 'reader'" class="mobile-preview-toggle" :aria-expanded="mobilePreview" @click="mobilePreview = !mobilePreview"><Icon :name="mobilePreview ? 'close' : 'panels'" :size="16" />{{ mobilePreview ? '返回编辑' : '分镜预览' }}</button></div>
        <div v-if="error" class="wb-storage-warning" role="alert"><Icon name="help" :size="16" /><span>{{ error }}</span><button v-if="!accountId" @click="exportOriginal">备份原记录</button><button @click="exportDraft">下载当前草稿</button><button @click="ask('reload')">重新读取</button></div>

        <main :inert="!!projects && (!projects.initialized || projects.busy)" id="comic-main" ref="workspace" tabindex="-1" :class="['workbench-grid', { 'show-live-preview': mobilePreview, 'reading-mode': step === 'reader' }]">
          <aside class="asset-library" aria-label="创作资源列表"><div class="library-heading"><h2>{{ step === 'storyboard' ? '分镜列表' : '角色库' }}</h2><span>{{ step === 'storyboard' ? '8 格分镜' : '共 2 个角色' }}</span></div><button class="wb-button primary new-draft-button" @click="ask('reset')"><Icon name="plus" :size="16" />新建漫画草稿</button><div class="library-search"><Icon name="search" :size="15" /><input v-model="libraryQuery" :aria-label="step === 'storyboard' ? '搜索分镜' : '搜索角色'" :placeholder="step === 'storyboard' ? '搜索分镜…' : '搜索角色…'"><button v-if="step !== 'storyboard'" :class="{ chosen: currentOnly }" :aria-pressed="currentOnly" aria-label="仅显示当前角色" @click="currentOnly = !currentOnly"><Icon name="filter" :size="14" /></button></div>
            <div v-if="step === 'storyboard'" class="library-panel-list"><div v-for="panel in visiblePanels" :key="panel.id" :class="['library-panel-row', { selected: selected.id === panel.id }]"><button class="library-panel-select" :aria-pressed="selected.id === panel.id" :aria-label="`选择第 ${draft.panels.indexOf(panel) + 1} 格：${panel.narrative}`" @click="openPanel(panel.id)"><AssetTile :preset="draft.samplePreset" :generated="panel.generatedImage" :index="panelArtIndex(panel)" :label="panel.narrative" /><span><strong>{{ String(draft.panels.indexOf(panel) + 1).padStart(2, '0') }} {{ panel.narrative }}</strong><small>{{ panel.emotion }}</small></span></button><div class="library-panel-reorder"><button :disabled="draft.panels.indexOf(panel) === 0" :aria-label="`上移第 ${draft.panels.indexOf(panel) + 1} 格`" @click="reorder(panel, -1)">↑</button><button :disabled="draft.panels.indexOf(panel) === 7" :aria-label="`下移第 ${draft.panels.indexOf(panel) + 1} 格`" @click="reorder(panel, 1)">↓</button></div></div><p v-if="!visiblePanels.length" class="empty-state">没有匹配的分镜。</p></div>
            <template v-else><div class="library-character-list"><button v-for="item in visibleCharacters" :key="item.id" :class="['library-character', { selected: characterId === item.id }]" :aria-pressed="characterId === item.id" :aria-label="`编辑角色 ${item.name}`" @click="openCharacter(item.id)"><AssetTile :preset="draft.samplePreset" :index="draft.characters.indexOf(item) * 4" :label="`${item.name}预设头像`" portrait /><span><span class="library-name">{{ item.name || '未命名' }}<small>{{ draft.characters.indexOf(item) === 0 ? '主角' : '伙伴' }}</small></span><span class="library-role-description">{{ item.details?.occupation || item.appearance }}</span></span><Icon name="chevron" :size="12" /></button><p v-if="!visibleCharacters.length" class="empty-state">没有匹配的角色。</p></div><div class="library-usage"><div class="mini-section-heading"><h3>本话出场</h3><span>{{ appearances }} / 8 格</span></div><div class="appearance-index"><button v-for="(panel, i) in draft.panels" :key="panel.id" :class="{ included: panel.characterIds.includes(characterId) }" :aria-label="`查看第 ${i + 1} 格`" @click="openPanel(panel.id)">{{ String(i + 1).padStart(2, '0') }}</button></div><p>选择分镜，查看角色如何走进故事。</p></div><div class="library-checklist"><h3>设定完成度</h3><div v-for="check in characterChecks" :key="check.label"><Icon :name="check.filled ? 'check' : 'note'" :size="13" :class="{ complete: check.filled }" /><span>{{ check.label }}</span><small>{{ check.filled ? '已填写' : '待填写' }}</small></div></div></template>
            <div class="library-bottom"><Icon name="folder" :size="15" /><span>第 01 话</span><small>草稿</small></div>
          </aside>

          <div v-if="step !== 'reader'" class="editor-column"><CharacterEditor v-if="step === 'characters'" :key="character.id" :character="character" :index="characterIndex" :draft="draft" :project-saved="projects?.id === draft.id" @reference="showReference" @next="navigate('storyboard')" /><StoryEditor v-else-if="step === 'story'" :draft="draft" @next="navigate('characters')" @planned="openPanel" /><StoryboardEditor v-else :key="selected.id" :draft="draft" :panel="selected" :index="selectedIndex" @cast="toggleCast" @reorder="reorder(selected, $event)" @reader="navigate('reader')" /></div>
          <ReaderPreview v-else class="full-reader" :draft="draft" :warnings="warnings" :saving="saving" :save-label="saveLabel" @edit="openPanel" @save="save" @settings="showUtility('settings')" @export="exportDraft" @export-png="openPngExport" />
          <LiveStoryboard v-if="step !== 'reader'" :draft="draft" :character-id="characterId" :mode="rightMode" @mode="rightMode = $event" @select="openPanel" @settings="showUtility('settings')" @reader="navigate('reader')" />
        </main>
        <p v-if="projects && !projects.initialized" class="project-connection" role="status">{{ projects.busy ? '正在打开账号中的漫画…' : '项目尚未连接，当前内容未改动。' }}<button v-if="!projects.busy" @click="ask('reload')">重试连接</button></p>
        <footer class="workbench-statusbar"><span><i class="orange-dot" />{{ current.name }} <span class="status-divider">/</span> 第 01 话</span><span>分镜插画 · 编辑不会自动生成 <span class="status-divider">|</span> {{ saveLabel }}</span></footer>
      </div>
    </div>
    <Transition name="wb-notice"><div v-if="message" class="wb-toast" role="status"><Icon name="check" :size="16" />{{ message }}</div></Transition>

    <dialog ref="modal" class="workbench-dialog" aria-labelledby="draft-confirm-title"><div class="dialog-title"><h2 id="draft-confirm-title">{{ pending === 'reset' ? '新建漫画草稿？' : pending === 'reload' ? '重新读取草稿？' : '替换原记录？' }}</h2><button class="square-button" aria-label="关闭确认" @click="modal?.close()"><Icon name="close" /></button></div><p>{{ pending === 'reset' ? accountId ? '新建将关闭当前未保存的修改；账号中已有项目会完整保留。' : '页面中未保存的修改会被替换。原本已保存的记录将保留，直到你再次点击保存。' : pending === 'reload' ? '重新读取会替换页面中未保存的内容，建议先下载备份。' : '原记录无法识别，确认后会用当前草稿替换它。请先下载原记录备份。' }}</p><div class="dialog-actions"><button class="wb-button" @click="modal?.close()">取消</button><button class="wb-button primary" @click="confirmAction">{{ pending === 'reset' ? '新建样例草稿' : pending === 'reload' ? '重新读取' : '确认替换并保存' }}</button></div></dialog>

    <dialog ref="utility" :class="['workbench-dialog', { 'reference-dialog': utilityKind === 'reference' }]" aria-labelledby="utility-title"><div class="dialog-title"><h2 id="utility-title">{{ { project: '项目与保存信息', settings: '画面与阅读设置', help: '映想漫画 · 创作指南', reference: '预设造型参考' }[utilityKind] }}</h2><button class="square-button" aria-label="关闭窗口" @click="closeUtility"><Icon name="close" /></button></div>
      <template v-if="utilityKind === 'project'"><label>作品名字<input v-model="draft.title" :disabled="saving || !!projects && !projects.initialized" maxlength="80"></label><div class="project-statistics"><div><strong>02</strong><span>主要角色</span></div><div><strong>08</strong><span>分镜草稿</span></div><div><strong>{{ draft.version }}</strong><span>{{ accountId ? '项目修订号' : '本地修订号' }}</span></div></div><p class="quiet-note">最近保存：{{ new Date(draft.updatedAt).toLocaleString('zh-CN') }}。{{ accountId ? '保存会写入当前账号的本机数据库；完整备份包（.zip）包含全部图片资产与 SHA-256 校验清单。' : '访客草稿仅保存在当前浏览器。' }}</p><div class="dialog-actions"><button type="button" class="wb-button" @click="openPngExport()">导出漫画 PNG</button><button type="button" class="wb-button" @click="exportDraft">下载 JSON 备份</button><button v-if="projects" type="button" class="wb-button" :disabled="saving || !projects.initialized || projects.id !== draft.id" @click="exportBackupZip">下载完整备份包（含图片）</button><button type="button" class="wb-button primary" :disabled="saving || !!projects && !projects.initialized" @click="save">{{ saving ? '处理中…' : '保存漫画' }}</button></div><section v-if="projects" class="account-projects" aria-labelledby="account-projects-title"><div class="mini-section-heading"><h3 id="account-projects-title">我的漫画</h3><button type="button" :disabled="saving" @click="refreshProjects?.()">刷新列表</button></div><p class="quiet-note">{{ projects.initialized ? '点击作品继续编辑；导入备份会创建隔离的新项目，不会覆盖已有作品。' : '正在连接项目空间，连接失败时可关闭窗口下载当前草稿。' }}</p><p v-if="projects.error || storageWarning" class="account-error" role="alert">{{ projects.error || storageWarning }}</p><p v-if="!projects.projects.length && projects.initialized" class="empty-state">还没有保存的漫画。写下第一篇，点击保存，或导入完整备份包。</p><div v-for="item in projects.projects" :key="item.id" class="account-project-item"><button type="button" class="account-project-row" :disabled="saving" :aria-current="item.id === projects.id ? 'true' : undefined" @click="chooseProject(item.id)"><Icon name="book" :size="22" /><span><strong>{{ item.title }}</strong><small>v{{ item.version }} · {{ new Date(item.updatedAt).toLocaleString('zh-CN') }}</small></span><Icon name="chevron" :size="16" /></button><button type="button" class="account-project-delete" :disabled="saving" :aria-label="`删除项目《${item.title}》`" @click="deleteSavedProject(item.id, item.title)">删除</button></div><div class="dialog-actions"><button v-if="projects.nextCursor" type="button" class="wb-button" :disabled="saving" @click="refreshProjects?.(true)">加载更多</button><button type="button" class="wb-button" :disabled="saving || !projects.initialized" @click="closeUtility(); ask('reset')">新建漫画</button><label class="wb-button backup-import-trigger" :class="{ disabled: saving || !projects.initialized }">导入完整备份包（.zip）<input type="file" accept=".zip,application/zip" :disabled="saving || !projects.initialized" @change="onImportBackup"></label><button v-if="hasLocalDraft" type="button" class="wb-button" :disabled="saving || !projects.initialized" @click="importLocalDraft">载入旧本地稿</button></div></section></template>
      <template v-else-if="utilityKind === 'settings'"><fieldset class="wb-style-options dialog-style-options"><legend>画风偏好</legend><label v-for="style in styleOptions" :key="style.id" :class="{ selected: draft.stylePreset === style.id }"><input v-model="draft.stylePreset" type="radio" name="dialog-style" :value="style.id"><strong>{{ style.name }}</strong></label></fieldset><ReadingSettings :draft="draft" /><p class="quiet-note">画风用于后续生成，阅读版式独立保存。切换版式不会重绘已有图片。</p><div class="dialog-actions"><button class="wb-button" @click="closeUtility">完成设置</button><button class="wb-button primary" @click="closeUtility(); navigate('reader')">查看阅读稿</button></div></template>
      <template v-else-if="utilityKind === 'reference'"><AssetTile :preset="draft.samplePreset" :index="referenceIndex" label="预先制作的角色造型样例" /><p>这是为界面预先制作的造型参考，用于展示角色与分镜的组织方式。修改名字、外观和服装，不会自动改变这张图。</p></template>
      <template v-else><div class="help-brand"><img src="/assets/brand/cat-muse-logo.png" alt="橘猫与雕像 Logo"><div><strong>让每个人成为漫画的主角</strong><span>YINGXIANG COMICS</span></div></div><ol class="workbench-help"><li><strong>构思故事</strong><p>写下梗概，选择画风和阅读方式。当前采用固定八格原创样例，可以逐格手动改写。</p></li><li><strong>塑造角色</strong><p>整理姓名、身份、外观、性格和制作备注。点击角色卡可以切换编辑。</p></li><li><strong>编排分镜</strong><p>修改动作、镜头、场景与对白。左右两侧都能定位分镜，重排保留这格的设定与对白。</p></li><li><strong>阅读并保存</strong><p>在阅读稿中审阅故事，登录后保存到本机账号数据库，访客保存到浏览器；支持导出长条与分页 PNG 图片，也可以下载 JSON 草稿备份。</p></li></ol><p class="sample-art-disclosure">未采用生成图的分镜显示内置样例。编辑文字或导出 PNG 不会自动调用 AI 服务。新 Logo 从橘猫与雕像的组合重新绘制，没有使用原照片。</p></template>
    </dialog>
    <ComicExportDialog ref="exportDialog" :draft="draft" @backup="exportDraft" />
  </div>
</template>
