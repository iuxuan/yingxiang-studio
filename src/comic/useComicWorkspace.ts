import { computed, onActivated, onBeforeUnmount, onDeactivated, ref, watch } from 'vue';
import { createCampusSampleDraft } from './campusSample.ts';
import { createProjectState } from '../projects/state.ts';
import { createProjectClient } from '../projects/client.ts';
import type { AuthClient } from '../auth/client.ts';
import { accountDraftStorage, isDraft, loadDraft, movePanel, saveDraft, storyWarnings, type ComicDraft, type DraftStorage, type Panel, type Step } from './draft.ts';

export const workflow = [
  { id: 'story' as Step, name: '构思与大纲', icon: 'note' },
  { id: 'characters' as Step, name: '角色设定', icon: 'people' },
  { id: 'storyboard' as Step, name: '分镜脚本', icon: 'panels' },
  { id: 'reader' as Step, name: '阅读预览', icon: 'book' },
];

function prepare(draft: ComicDraft) {
  draft.characters.forEach((character, index) => {
    const sample = character.name === '阿青' && character.appearance.includes('上班族');
    character.details ??= {
      age: sample ? '26' : '', gender: sample ? '男' : '未设定',
      occupation: sample ? '上班族' : index === 1 && character.name === '橘子' ? '陪伴伙伴' : '',
      summary: sample ? '认真生活的普通人，在忙碌的日常里，仍然期待一点温柔。' : character.appearance.slice(0, 120),
      backstory: sample ? '结束忙碌的工作，推开家门的那一刻，疲惫还没有散去。直到发现橘子正郑重其事地等着自己，平常的一天有了意料之外的收尾。' : '',
      notes: '',
    };
  });
  return draft;
}

export function useComicWorkspace(accountId?: string, auth?: AuthClient) {
  let storage: DraftStorage | null = null;
  try { storage = accountDraftStorage(window.localStorage, accountId); } catch { /* Keep editing available without persistence. */ }
  let loaded = loadDraft(storage), baseline = loaded.raw;
  let replaceApproved = loaded.status !== 'invalid';
  const remote = accountId && auth ? createProjectState(createProjectClient(auth)) : null;
  const projects = remote?.state;
  let active = true;
  const touched = ref(false);
  onActivated(() => { active = true; }); onDeactivated(() => { active = false; });
  const draft = ref(prepare(remote ? createCampusSampleDraft() : loaded.draft));
  const dirty = ref(!!remote || loaded.status !== 'loaded');
  const storageWarning = ref(loaded.status === 'invalid' ? '原草稿格式无法识别，已打开临时样例。原记录未被覆盖。' : loaded.status === 'unavailable' ? '本地存储不可用。请下载草稿备份，以保留当前修改。' : '');
  const message = ref('');
  const selectedId = ref(draft.value.panels[0]!.id);
  const selected = computed(() => draft.value.panels.find(p => p.id === selectedId.value) ?? draft.value.panels[0]!);
  const selectedIndex = computed(() => draft.value.panels.findIndex(p => p.id === selected.value.id));
  const characterId = ref(draft.value.characters[0]!.id);
  const characterIndex = computed(() => Math.max(0, draft.value.characters.findIndex(c => c.id === characterId.value)));
  const character = computed(() => draft.value.characters[characterIndex.value]!);
  const warnings = computed(() => storyWarnings(draft.value));
  const modal = ref<HTMLDialogElement | null>(null);
  const pending = ref<'reset' | 'replace' | 'reload'>('reset');
  const readStep = (): Step => workflow.find(item => location.hash === `#comic/${item.id}`)?.id ?? 'characters';
  const step = ref<Step>(readStep());
  const current = computed(() => workflow.find(item => item.id === step.value)!);
  const currentIndex = computed(() => workflow.findIndex(item => item.id === step.value));
  const unsavedEdits = computed(() => dirty.value && touched.value);
  const saving = computed(() => remote?.state.busy ?? false);
  const saveLabel = computed(() => saving.value ? '正在处理…' : dirty.value ? '有未保存修改' : accountId && remote?.state.id ? `已保存到账号 · v${draft.value.version}` : '已保存到此浏览器');
  const error = computed(() => storageWarning.value || projects?.error || '');
  watch(draft, () => { dirty.value = true; touched.value = true; message.value = ''; }, { deep: true, flush: 'sync' });
  function navigate(next: Step) { step.value = next; location.hash = `comic/${next}`; }
  function syncRoute() { step.value = readStep(); }
  async function save() {
    if (remote) {
      if (!remote.state.initialized || remote.state.busy) return;
      if (!isDraft(draft.value)) { storageWarning.value = '漫画数据不完整，当前修改尚未保存。'; return; }
      storageWarning.value = '';
      const before = JSON.stringify(draft.value);
      const result = await remote.save(JSON.parse(before));
      if (!result) return;
      // Edits made while a request is running must never be erased or marked saved.
      if (JSON.stringify(draft.value) === JSON.stringify(result.snapshot)) {
        draft.value = prepare(result.saved); dirty.value = false; touched.value = false;
      } else {
        draft.value.version = result.saved.version; draft.value.updatedAt = result.saved.updatedAt;
        dirty.value = true; touched.value = true;
      }
      message.value = dirty.value ? '上次提交已保存；后续修改还未保存，请再次保存。' : '漫画已保存到当前账号。';
      return;
    }
    if (!replaceApproved) { ask('replace'); return; }
    const result = saveDraft(storage, draft.value, baseline);
    if (result.status === 'saved') {
      draft.value = result.draft; baseline = result.raw; dirty.value = false; touched.value = false;
      storageWarning.value = ''; message.value = '草稿已保存到当前浏览器。';
    } else storageWarning.value = result.status === 'conflict' ? '另一个页面已保存更新。本次修改没有覆盖它，请先下载当前草稿备份，再重新读取。'
      : result.status === 'invalid' ? '部分设定或角色关联超出支持范围，请检查后再保存。' : '保存失败，修改仍保留在页面中。请先下载草稿备份。';
  }
  function ask(action: typeof pending.value) { pending.value = action; modal.value?.showModal(); }
  async function confirmAction() {
    modal.value?.close();
    if (pending.value === 'replace') { replaceApproved = true; save(); return; }
    if (remote) {
      if (remote.state.busy) return;
      if (pending.value === 'reload') {
        if (remote.state.id) await openProject(remote.state.id, true);
        else await initializeProjects();
      } else {
        remote.reset(); draft.value = prepare(createCampusSampleDraft()); dirty.value = true; touched.value = true;
        storageWarning.value = ''; resetSelection();
      }
      return;
    }
    if (pending.value === 'reload') {
      loaded = loadDraft(storage); baseline = loaded.raw; replaceApproved = loaded.status !== 'invalid';
      draft.value = prepare(loaded.draft); dirty.value = loaded.status !== 'loaded';
      storageWarning.value = ['loaded', 'empty'].includes(loaded.status) ? '' : '本地记录仍无法读取。临时样例不会自动覆盖原记录。';
      message.value = loaded.status === 'loaded' ? '已重新读取本地草稿。' : '已打开临时样例。';
    } else {
      draft.value = prepare(createCampusSampleDraft()); replaceApproved = true; dirty.value = true;
      storageWarning.value = ''; message.value = '已新建样例。再次保存时才会替换本地记录。';
    }
    touched.value = false; selectedId.value = draft.value.panels[0]!.id; characterId.value = draft.value.characters[0]!.id; navigate('characters');
  }
  function resetSelection() { selectedId.value = draft.value.panels[0]!.id; characterId.value = draft.value.characters[0]!.id; }
  async function openProject(id: string, confirmed = false) {
    if (!remote || remote.state.busy) return false;
    if (!confirmed && unsavedEdits.value && !window.confirm('打开项目会关闭当前未保存的修改。建议先保存或下载备份。确认继续？')) return false;
    const next = await remote.load(id);
    if (!next) return false;
    remote.state.initialized = true;
    draft.value = prepare(next); dirty.value = false; touched.value = false; storageWarning.value = ''; resetSelection();
    message.value = '已打开账号中的漫画项目。'; return true;
  }
  async function initializeProjects() {
    if (!remote) return;
    const ok = await remote.refresh();
    if (!ok) return;
    if (remote.state.projects.length && !await openProject(remote.state.projects[0]!.id, true)) return;
    remote.state.initialized = true;
  }
  // Previous browser-only account drafts remain recoverable and require an explicit import.
  const hasLocalDraft = loaded.status === 'loaded';
  async function importLocalDraft() {
    if (!remote || remote.state.busy) return;
    if (unsavedEdits.value && !window.confirm('载入旧本地稿会替换当前未保存修改，继续？')) return;
    const local = loadDraft(storage);
    if (local.status !== 'loaded') { storageWarning.value = '旧本地稿无法读取，原记录未改动。'; return; }
    const next = JSON.parse(JSON.stringify(prepare(local.draft))) as ComicDraft;
    next.id = crypto.randomUUID(); next.version = 1; next.updatedAt = new Date().toISOString();
    remote.reset(); draft.value = next; dirty.value = true; touched.value = true; storageWarning.value = ''; resetSelection();
    message.value = '旧本地稿已载入为新项目，点击保存后才会写入账号。';
  }
  if (remote) { storageWarning.value = ''; void initializeProjects(); }
  function download(text: string, filename: string) {
    const url = URL.createObjectURL(new Blob([text], { type: 'application/json' }));
    const anchor = document.createElement('a'); anchor.href = url; anchor.download = filename; anchor.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  function exportDraft() { download(JSON.stringify(draft.value, null, 2), `映想漫画-草稿-${draft.value.id}.json`); message.value = '已下载 JSON 草稿备份，包含当前设定与分镜文字。'; }
  function exportOriginal() { if (baseline !== null) { download(baseline, '映想漫画-原始草稿记录.json'); message.value = '原记录已原样下载，未被覆盖。'; } }
  function selectPanel(id: string) { selectedId.value = id; navigate('storyboard'); }
  function selectCharacter(id: string) { characterId.value = id; navigate('characters'); }
  function changeFormat() { draft.value.direction = draft.value.format === 'VERTICAL_STRIP' ? 'TOP_TO_BOTTOM' : 'LEFT_TO_RIGHT'; }
  function reorder(panel: Panel, offset: -1 | 1) {
    if (movePanel(draft.value, panel.id, offset)) message.value = `分镜已移至第 ${draft.value.panels.findIndex(p => p.id === panel.id) + 1} 格，设定与对白已随格保留。`;
  }
  function toggleCast(id: string, event: Event) {
    if ((event.target as HTMLInputElement).checked) selected.value.characterIds.push(id);
    else {
      selected.value.characterIds = selected.value.characterIds.filter(value => value !== id);
      selected.value.dialogues.forEach(d => {
        if (d.speakerId === id) {
          d.speakerId = null;
          if (d.kind === 'SPEECH') d.kind = 'NARRATION';
        }
      });
    }
  }
  function speakerName(id: string | null) { return draft.value.characters.find(c => c.id === id)?.name || '旁白 / 文字'; }
  function beforeUnload(event: BeforeUnloadEvent) { if (unsavedEdits.value) { event.preventDefault(); event.returnValue = ''; } }
  function keySave(event: KeyboardEvent) { if (active && (event.metaKey || event.ctrlKey) && event.key === 's') { event.preventDefault(); save(); } }
  window.addEventListener('hashchange', syncRoute); window.addEventListener('beforeunload', beforeUnload); window.addEventListener('keydown', keySave);
  onBeforeUnmount(() => { remote?.dispose(); window.removeEventListener('hashchange', syncRoute); window.removeEventListener('beforeunload', beforeUnload); window.removeEventListener('keydown', keySave); });
  return { projects, saving, saveLabel, error, hasLocalDraft, importLocalDraft, openProject, refreshProjects: (more = false) => remote?.state.initialized ? remote.refresh(more) : initializeProjects(), draft, dirty, unsavedEdits, storageWarning, message, selectedId, selected, selectedIndex, characterId, characterIndex, character, warnings,
    modal, pending, step, current, currentIndex, navigate, save, ask, confirmAction, exportDraft, exportOriginal,
    selectPanel, selectCharacter, changeFormat, reorder, toggleCast, speakerName };
}
