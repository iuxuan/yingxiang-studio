<script setup lang="ts">
import { computed, nextTick, onActivated, onDeactivated, onBeforeUnmount, ref, watch } from 'vue';
import PanelFrame from './components/PanelFrame.vue';
import { createSampleDraft, loadDraft, movePanel, saveDraft, shotOptions, storyWarnings, styleOptions, type Step, type Panel } from './draft.ts';
import './comic.css';

const steps: { id: Step; name: string; note: string }[] = [
  { id: 'characters', name: '角色设定', note: '让主角有自己的模样' },
  { id: 'story', name: '故事构想', note: '给日常一个小小的转折' },
  { id: 'storyboard', name: '分镜编排', note: '把故事变成八个瞬间' },
  { id: 'reader', name: '阅读预览', note: '从读者的视角再看一遍' },
];
let storage: Storage | null = null;
try { storage = window.localStorage; } catch { /* Editing works without persistence. */ }
let loaded = loadDraft(storage);
let baseline = loaded.raw;
let replaceApproved = loaded.status !== 'invalid';
const draft = ref(loaded.draft);
const dirty = ref(loaded.status !== 'loaded');
let active = true;
let touched = false;
onActivated(() => { active = true; });
onDeactivated(() => { active = false; });
const storageWarning = ref(loaded.status === 'invalid' ? '原草稿格式无法识别，已打开临时样例，原记录未被覆盖。' : loaded.status === 'unavailable' ? '浏览器存储暂不可用。你仍可编辑并下载草稿备份。' : '');
const message = ref('');
const selectedId = ref(draft.value.panels[0]!.id);
const selected = computed(() => draft.value.panels.find(panel => panel.id === selectedId.value) ?? draft.value.panels[0]!);
const selectedIndex = computed(() => draft.value.panels.findIndex(panel => panel.id === selected.value.id));
const warnings = computed(() => storyWarnings(draft.value));
const styleName = computed(() => styleOptions.find(style => style.id === draft.value.stylePreset)!.name);
const heading = ref<HTMLElement | null>(null);
const modal = ref<HTMLDialogElement | null>(null);
const pending = ref<'reset' | 'replace' | 'reload'>('reset');
const readStep = (): Step => steps.find(step => location.hash === `#comic/${step.id}`)?.id ?? 'characters';
const step = ref<Step>(readStep());
const currentIndex = computed(() => steps.findIndex(item => item.id === step.value));
const current = computed(() => steps[currentIndex.value]!);
const titles: Record<Step, string> = { characters: '先认识一下，故事的主角。', story: '每个小故事，都值得被画下来。', storyboard: '用八个瞬间，讲好一个故事。', reader: '换一个视角，读读你的故事。' };
const subtitles: Record<Step, string> = {
  characters: '从你自己、身边的人，或一位原创角色开始。留住那些让人一眼认出的细节。',
  story: '写下你想记住的一件事，再选择它的表达方式。画风与阅读版式可以分别调整。',
  storyboard: '交代环境、推进动作、留住情绪。逐格审阅，每一格只讲一个关键瞬间。',
  reader: '这里预览分镜顺序、动作与对白。画面仍是结构占位，尚未生成漫画成品。',
};
watch(draft, () => { dirty.value = true; touched = true; message.value = ''; }, { deep: true, flush: 'sync' });
function syncRoute() { step.value = readStep(); }
function navigate(next: Step) {
  step.value = next; location.hash = `comic/${next}`;
  window.scrollTo({ top: 0, behavior: 'instant' }); nextTick(() => heading.value?.focus());
}
function save() {
  if (!replaceApproved) { ask('replace'); return; }
  const result = saveDraft(storage, draft.value, baseline);
  if (result.status === 'saved') {
    draft.value = result.draft; baseline = result.raw; dirty.value = false; touched = false;
    storageWarning.value = ''; message.value = '草稿已保存到当前浏览器。';
  } else storageWarning.value = result.status === 'conflict' ? '另一个页面更新了本地草稿。本次修改未覆盖它；请先下载备份，再重新读取。'
    : result.status === 'invalid' ? '草稿中有不支持的字段或关联，请检查角色与分镜。' : '保存失败，当前修改仍在页面中。请下载草稿备份，稍后重试。';
}
function ask(action: typeof pending.value) { pending.value = action; modal.value?.showModal(); }
function confirmAction() {
  modal.value?.close();
  if (pending.value === 'replace') { replaceApproved = true; save(); return; }
  if (pending.value === 'reload') {
    loaded = loadDraft(storage); baseline = loaded.raw; replaceApproved = loaded.status !== 'invalid';
    draft.value = loaded.draft; dirty.value = loaded.status !== 'loaded';
    storageWarning.value = loaded.status === 'loaded' || loaded.status === 'empty' ? '' : '本地记录仍无法读取。临时样例不会自动覆盖原记录。';
    message.value = loaded.status === 'loaded' ? '已重新读取本地草稿。' : '已打开临时样例。';
  } else {
    draft.value = createSampleDraft(); replaceApproved = true; dirty.value = true;
    storageWarning.value = ''; message.value = '已新建样例草稿，点击保存后才会替换本地记录。';
  }
  touched = false; selectedId.value = draft.value.panels[0]!.id; navigate('characters');
}
function exportDraft() {
  downloadText(JSON.stringify(draft.value, null, 2), `映想漫画-草稿-${draft.value.id}.json`);
  message.value = '已下载 JSON 草稿备份，包含文字与设定，不是漫画图片。';
}
function exportOriginal() {
  if (baseline !== null) {
    downloadText(baseline, '映想漫画-无法识别的原记录.json');
    message.value = '已下载原记录的原始内容，未覆盖或修改它。';
  }
}
function downloadText(text: string, filename: string) {
  const url = URL.createObjectURL(new Blob([text], { type: 'application/json' }));
  const anchor = document.createElement('a'); anchor.href = url; anchor.download = filename;
  anchor.click(); setTimeout(() => URL.revokeObjectURL(url), 1000);
}
function changeFormat() { draft.value.direction = draft.value.format === 'VERTICAL_STRIP' ? 'TOP_TO_BOTTOM' : 'LEFT_TO_RIGHT'; }
function reorder(panel: Panel, direction: -1 | 1) {
  if (movePanel(draft.value, panel.id, direction)) message.value = `已将分镜移至第 ${draft.value.panels.findIndex(p => p.id === panel.id) + 1} 格，角色和对白随格保留。`;
}
function toggleCast(characterId: string, event: Event) {
  if ((event.target as HTMLInputElement).checked) selected.value.characterIds.push(characterId);
  else {
    selected.value.characterIds = selected.value.characterIds.filter(id => id !== characterId);
    selected.value.dialogues.forEach(d => { if (d.speakerId === characterId) { d.speakerId = null; d.kind = 'NARRATION'; } });
  }
}
function speakerName(id: string | null) { return draft.value.characters.find(c => c.id === id)?.name || '旁白 / 文字'; }
function beforeUnload(event: BeforeUnloadEvent) { if (dirty.value && touched) { event.preventDefault(); event.returnValue = ''; } }
function keySave(event: KeyboardEvent) { if (active && (event.metaKey || event.ctrlKey) && event.key === 's') { event.preventDefault(); save(); } }
window.addEventListener('hashchange', syncRoute); window.addEventListener('beforeunload', beforeUnload); window.addEventListener('keydown', keySave);
onBeforeUnmount(() => { window.removeEventListener('hashchange', syncRoute); window.removeEventListener('beforeunload', beforeUnload); window.removeEventListener('keydown', keySave); });
</script>

<template>
  <div class="comic-app">
    <a class="skip-link" href="#comic-main" @click.prevent="heading?.focus()">跳到主要内容</a>
    <aside class="comic-sidebar">
      <a class="comic-brand" href="#comic/characters"><span class="comic-brand-mark">映</span><span>映想漫画<small>YINGXIANG COMICS</small></span></a>
      <button class="comic-new" @click="ask('reset')"><span>＋</span> 新建样例草稿</button>
      <div class="sidebar-label">创作一篇漫画 <span>01 — 04</span></div>
      <nav class="comic-steps" aria-label="漫画创作步骤"><a v-for="(item, index) in steps" :key="item.id" :href="`#comic/${item.id}`" :aria-current="step === item.id ? 'step' : undefined" :class="{ active: step === item.id }" @click.prevent="navigate(item.id)"><span class="step-number">{{ String(index + 1).padStart(2, '0') }}</span><span><strong>{{ item.name }}</strong><small>{{ item.note }}</small></span><span class="step-arrow" aria-hidden="true">↗</span></a></nav>
      <div class="comic-sidebar-bottom"><div class="sidebar-quote"><span>每个人都有<br>值得被画下的故事。</span><small>MAKE YOURSELF THE MAIN CHARACTER.</small><i aria-hidden="true">✳</i></div><a href="#explore" class="legacy-link">旧版图像示例工作室 <span>↗</span></a><div class="sidebar-foot">本地创作原型 <span>T02 / 2026</span></div></div>
    </aside>
    <div class="comic-shell">
      <header class="comic-topbar"><div class="comic-breadcrumb"><span>我的漫画</span><span>/</span><strong>{{ current.name }}</strong></div><div class="comic-top-actions"><span class="save-state" :class="{ unsaved: dirty }"><i />{{ dirty ? '尚未保存' : '已保存到此浏览器' }}</span><button class="comic-btn small outline backup-button" @click="exportDraft">下载草稿</button><button class="comic-btn small ink" @click="save">保存草稿 <kbd>⌘ S</kbd></button></div></header>
      <main id="comic-main" class="comic-main">
        <div v-if="storageWarning" class="comic-warning" role="alert"><p>{{ storageWarning }}</p><div><button v-if="!replaceApproved" @click="exportOriginal">下载原记录</button><button @click="exportDraft">下载当前草稿</button><button @click="ask('reload')">重新读取</button></div></div>
        <div v-if="message" class="comic-status" role="status">{{ message }}</div>
        <div class="comic-page-heading"><div><p class="comic-eyebrow">YOUR STORY, FRAME BY FRAME <span>／ {{ String(currentIndex + 1).padStart(2, '0') }}</span></p><h1 ref="heading" tabindex="-1">{{ titles[step] }}</h1><p class="comic-subtitle">{{ subtitles[step] }}</p></div><span class="chapter-badge">CHAPTER<br><strong>01</strong></span></div>
        <div class="prototype-notice"><span class="notice-symbol" aria-hidden="true">i</span><p><strong>创作流程样例</strong> · 原创 8 格《我与猫的加班之夜》。可编辑、保存与预览；没有调用 AI，画面为构图占位。改写故事后，请同步审阅分镜。</p></div>

        <div v-if="step === 'characters'" class="character-layout">
          <section class="character-editor" aria-label="角色设定表单"><div class="section-line"><h2>你的故事，由谁出演？</h2><span>2 位主要角色</span></div>
            <article v-for="(character, index) in draft.characters" :key="character.id" class="character-card"><div class="character-card-heading"><span class="character-avatar" :class="{ cat: index === 1 }">{{ index === 0 ? '主' : '伴' }}</span><div><h3>{{ index === 0 ? '故事的主角' : '重要的伙伴' }}</h3><p>{{ index === 0 ? '你自己，或一个原创角色' : '让故事发生联系的另一位角色' }}</p></div><span class="card-tag">角色 {{ String(index + 1).padStart(2, '0') }}</span></div><div class="character-fields"><label>怎么称呼 TA<input v-model="character.name" maxlength="40" placeholder="角色姓名"></label><label>一眼认出的特征<input v-model="character.traits" maxlength="300" placeholder="例如：圆眼镜、短黑发"></label><label class="field-wide">外观设定<textarea v-model="character.appearance" rows="2" maxlength="500" /></label><label class="field-wide">这一篇的服装<input v-model="character.costume" maxlength="300"></label></div></article>
            <p class="field-hint">先保持同一套外观与服装。参考照片和角色图确认会在后续版本加入；改名后请自行同步样例动作与对白。</p>
          </section>
          <aside class="creative-preview"><div class="preview-header"><span>故事预览板</span><span class="live-tag">原创样例</span></div><div class="preview-copy"><p class="comic-eyebrow">A SMALL STORY ABOUT US</p><h2>{{ draft.title || '还未命名的故事' }}</h2><p>有时候，一点小小的陪伴，<br>就能接住疲惫的一天。</p></div><div class="preview-mosaic"><PanelFrame v-for="(panel, index) in draft.panels.slice(0, 4)" :key="panel.id" :panel="panel" :number="index + 1" compact /></div><div class="preview-caption"><span>01 — 08</span><p>先写人物，再讲故事。<br>让每个瞬间，都有来处。</p></div><div class="preview-credit">STRUCTURE ONLY · NOT GENERATED</div></aside>
        </div>

        <div v-else-if="step === 'story'" class="story-layout">
          <section class="comic-sheet"><div class="section-line"><h2>想讲一个怎样的故事？</h2><span>故事草稿</span></div><label>作品名字<input v-model="draft.title" maxlength="80" placeholder="为你的故事起一个名字"></label><label>用几句话，说说发生了什么<textarea v-model="draft.storyBrief" rows="5" maxlength="1200" placeholder="谁，在什么地方，经历了什么变化？"></textarea><span class="field-count">{{ draft.storyBrief.length }} / 1200</span></label><div class="story-beats"><div><span>起</span><strong>一个平常的开始</strong><p>谁出现了？TA 想做什么？</p></div><div><span>转</span><strong>一点意料之外</strong><p>发生了什么小小的变化？</p></div><div><span>落</span><strong>留下一种感受</strong><p>读完之后，希望记住什么？</p></div></div><p class="field-hint">当前分镜来自固定样例，修改梗概不会自动生成或重写分镜。下一步可以逐格手动编辑。</p></section>
          <section class="comic-sheet style-sheet"><div class="section-line"><h2>选一种表达方式</h2><span>偏好设置</span></div><fieldset class="style-options"><legend>画面风格</legend><label v-for="style in styleOptions" :key="style.id" class="style-option" :class="{ selected: draft.stylePreset === style.id }"><input v-model="draft.stylePreset" type="radio" name="style" :value="style.id"><span class="style-mark">{{ style.mark }}</span><span><strong>{{ style.name }}</strong><small>{{ style.note }}</small></span></label></fieldset><p class="field-hint">三种风格目前只保存偏好，尚未验证真实出图效果。</p><div class="format-fields"><label>阅读版式<select v-model="draft.format" @change="changeFormat"><option value="VERTICAL_STRIP">长条 · 向下滚动</option><option value="PAGED">页漫 · 每页四格</option></select></label><label>格序方向<select v-model="draft.direction"><option v-if="draft.format === 'VERTICAL_STRIP'" value="TOP_TO_BOTTOM">从上到下</option><template v-else><option value="LEFT_TO_RIGHT">从左到右</option><option value="RIGHT_TO_LEFT">从右到左</option></template></select></label></div></section>
        </div>

        <section v-else-if="step === 'storyboard'" class="storyboard-workspace" aria-label="分镜编辑器">
          <div class="panel-list"><div class="section-line"><h2>八个瞬间</h2><span>08 PANELS</span></div><div v-for="(panel, index) in draft.panels" :key="panel.id" class="panel-list-row" :class="{ selected: selected.id === panel.id }"><button class="panel-select" :aria-pressed="selected.id === panel.id" :aria-label="`编辑第 ${index + 1} 格：${panel.narrative}`" @click="selectedId = panel.id"><span>{{ String(index + 1).padStart(2, '0') }}</span><span><strong>{{ panel.narrative || '待填写叙事目的' }}</strong><small>{{ shotOptions.find(s => s.id === panel.shot)?.name }} · {{ panel.emotion || '待填写情绪' }}</small></span></button><div class="panel-move"><button :disabled="index === 0" :aria-label="`上移第 ${index + 1} 格`" @click="reorder(panel, -1)">↑</button><button :disabled="index === 7" :aria-label="`下移第 ${index + 1} 格`" @click="reorder(panel, 1)">↓</button></div></div><p class="field-hint">调整格序会保留这一格的角色、镜头与对白。重排后请再次检查叙事连续性。</p></div>
          <div class="panel-detail" :key="selected.id"><div class="section-line"><h2>第 {{ String(selectedIndex + 1).padStart(2, '0') }} 格 <span>／ 分镜笔记</span></h2><span>手动编辑</span></div><div class="panel-detail-top"><PanelFrame :panel="selected" :number="selectedIndex + 1" /><div class="panel-camera-fields"><label>叙事目的<input v-model="selected.narrative" maxlength="1000"></label><label>景别<select v-model="selected.shot"><option v-for="shot in shotOptions" :key="shot.id" :value="shot.id">{{ shot.name }}</option></select></label><label>视角<input v-model="selected.angle" maxlength="1000"></label></div></div><div class="panel-fields"><label class="field-wide">主要动作<textarea v-model="selected.action" rows="2" maxlength="1000" /></label><label>场景<input v-model="selected.scene" maxlength="1000"></label><label>情绪<input v-model="selected.emotion" maxlength="1000"></label><fieldset class="cast-field field-wide"><legend>出场角色</legend><label v-for="character in draft.characters" :key="character.id"><input type="checkbox" :checked="selected.characterIds.includes(character.id)" :disabled="selected.characterIds.length === 1 && selected.characterIds.includes(character.id)" @change="toggleCast(character.id, $event)">{{ character.name || '未命名角色' }}</label></fieldset><div class="dialogue-fields field-wide"><div class="section-line"><h3>对白与文字</h3><span>独立文字层</span></div><div v-for="dialogue in selected.dialogues" :key="dialogue.id" class="dialogue-row"><label>说话者<select v-model="dialogue.speakerId" @change="dialogue.kind = dialogue.speakerId ? 'SPEECH' : 'NARRATION'"><option :value="null">旁白 / 文字</option><option v-for="character in draft.characters.filter(c => selected.characterIds.includes(c.id))" :key="character.id" :value="character.id">{{ character.name || '未命名角色' }}</option></select></label><label>文字内容<textarea v-model="dialogue.text" rows="2" maxlength="500" /></label></div></div><label class="field-wide">连续性提醒<input v-model="selected.continuity" maxlength="1000"></label></div></div>
        </section>

        <div v-else class="reader-layout"><aside class="reader-notes comic-sheet"><span class="comic-eyebrow">READING ROOM</span><h2>{{ draft.title || '未命名漫画' }}</h2><p>{{ draft.storyBrief }}</p><dl><div><dt>画风偏好</dt><dd>{{ styleName }}</dd></div><div><dt>阅读版式</dt><dd>{{ draft.format === 'PAGED' ? '页漫 · 每页四格' : '长条 · 向下滚动' }}</dd></div><div><dt>格序</dt><dd>{{ draft.direction === 'RIGHT_TO_LEFT' ? '右 → 左，再向下' : draft.direction === 'LEFT_TO_RIGHT' ? '左 → 右，再向下' : '从上到下' }}</dd></div><div><dt>内容来源</dt><dd>原创样例与手动编辑</dd></div></dl><div class="reader-check"><h3>审阅提示 <span>{{ warnings.length }}</span></h3><ul v-if="warnings.length"><li v-for="warning in warnings" :key="warning">{{ warning }}</li></ul><p v-else>基础字段齐全。请继续人工检查格序、角色和情节衔接；这不代表专业评审通过。</p></div><p class="field-hint">不满意的地方随时回到分镜修改。当前可下载文字草稿；漫画图片导出尚未开放。</p><button class="comic-btn outline" @click="navigate('storyboard')">← 返回修改分镜</button></aside><section class="reader-content" :class="{ 'page-mode': draft.format === 'PAGED', 'right-to-left': draft.direction === 'RIGHT_TO_LEFT' }" aria-label="漫画阅读预览"><div class="reader-cover"><span>映想漫画 · 分镜阅读稿</span><h2>{{ draft.title || '未命名漫画' }}</h2><p>8 个瞬间 / {{ draft.characters.map(c => c.name || '未命名').join(' & ') }}</p><small>构图占位，非 AI 生成成品</small></div><div v-for="page in [draft.panels.slice(0, 4), draft.panels.slice(4)]" :key="page[0]!.id" class="reader-page"><article v-for="panel in page" :key="panel.id" class="reader-panel"><PanelFrame :panel="panel" :number="draft.panels.indexOf(panel) + 1" /><div class="reader-panel-copy"><span class="reader-action">{{ panel.action || '此格动作待补充' }}</span><div v-for="dialogue in panel.dialogues.filter(d => d.text.trim())" :key="dialogue.id" class="reader-dialogue"><span>{{ speakerName(dialogue.speakerId) }}</span><p>{{ dialogue.text }}</p></div></div></article></div><div class="reader-end">— 待续的，是你的想象 —</div></section></div>

        <footer class="comic-workflow-footer"><div><span class="footer-step">{{ String(currentIndex + 1).padStart(2, '0') }} / 04</span><p>{{ step === 'reader' ? '读一遍，故事会告诉你还缺什么。' : '先把故事讲好，再让画面发生。' }}</p></div><div><button v-if="currentIndex > 0" class="comic-btn outline" @click="navigate(steps[currentIndex - 1]!.id)">← 上一步</button><button v-if="currentIndex < 3" class="comic-btn ink" @click="navigate(steps[currentIndex + 1]!.id)">{{ ['去写故事', '编排分镜', '阅读我的故事'][currentIndex] }} <span>→</span></button><button v-else class="comic-btn ink" @click="save">保存这篇草稿 <span>↗</span></button></div></footer>
        <p class="comic-local-note">草稿仅保存在当前浏览器。不会自动同步到账号或其他设备，请及时保存与下载备份。</p>
      </main>
    </div>
    <dialog ref="modal" class="comic-confirm" aria-labelledby="confirm-title"><span class="comic-eyebrow">DRAFT MANAGEMENT</span><h2 id="confirm-title">{{ pending === 'reset' ? '开始一份新的样例草稿？' : pending === 'reload' ? '重新读取本地草稿？' : '用当前草稿替换原记录？' }}</h2><p>{{ pending === 'reset' ? '页面中尚未保存的修改将被替换。已保存的本地记录会保留，直到你再次点击保存。' : pending === 'reload' ? '页面中未保存的修改将被替换。建议先取消并下载一份草稿备份。' : '原记录格式无法识别。确认后会用当前页面的内容替换它，请先做好备份。' }}</p><div><button class="comic-btn outline" @click="modal?.close()">取消</button><button class="comic-btn ink" @click="confirmAction">{{ pending === 'reset' ? '新建样例' : pending === 'reload' ? '重新读取' : '确认替换并保存' }}</button></div></dialog>
  </div>
</template>
