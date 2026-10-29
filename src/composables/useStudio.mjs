import { computed, inject, onBeforeUnmount, provide, reactive, watch } from 'vue';
import { artworks, filterArtworks, getArtwork, styleLabel } from '../lib/data.mjs';
import { loadWorkspace, saveWorkspace } from '../lib/storage.mjs';
import { generateDemo, validateRequest } from '../lib/generation.mjs';

const studioKey = Symbol('yingxiang-studio');
const pages = ['explore', 'create', 'history', 'favorites'];
const defaultForm = () => ({ prompt: '', style: 'photo', ratio: '3:4', count: 1, negativePrompt: '' });

export function createStudio({ storage, initialPage = 'explore', generator = generateDemo } = {}) {
  const workspace = reactive(loadWorkspace(storage));
  const state = reactive({
    page: pages.includes(initialPage) ? initialPage : 'explore', query: '', category: 'all', sort: 'curated',
    density: 'comfortable', form: defaultForm(), heroPrompt: '', advanced: false, busy: false,
    result: null, resultIndex: 0, error: '', modal: null, selectedId: null, toast: null,
  });
  let toastTimer;
  let controller;
  let disposed = false;
  let messageId = 0;

  function notify(message, tone = 'success', action = null) {
    if (disposed) return;
    state.toast = { id: ++messageId, message, tone, action };
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { state.toast = null; }, action ? 6000 : 3400);
  }
  function persist() { return saveWorkspace(storage, workspace); }
  function navigate(page, { preserveSearch = false } = {}) {
    if (!pages.includes(page)) return;
    state.page = page;
    if (!preserveSearch) { state.query = ''; state.category = 'all'; }
  }
  function updateQuery(query) {
    state.query = query;
    if (state.page === 'create') navigate('explore', { preserveSearch: true });
  }
  const visibleArtworks = computed(() => {
    const items = filterArtworks({ category: state.category, query: state.query,
      favoriteIds: state.page === 'favorites' ? workspace.favorites : null });
    return state.sort === 'name' ? [...items].sort((a, b) => a.title.localeCompare(b.title, 'zh-CN')) : items;
  });
  const visibleHistory = computed(() => {
    const query = state.query.trim().toLocaleLowerCase();
    return workspace.history.filter(record => !query || `${record.prompt} ${styleLabel(record.style)}`.toLocaleLowerCase().includes(query));
  });
  const selectedArtwork = computed(() => getArtwork(state.selectedId));
  const resultArtwork = computed(() => getArtwork(state.result?.imageIds[state.resultIndex]) || getArtwork(state.result?.imageIds[0]));
  function isFavorite(id) { return workspace.favorites.includes(id); }
  function toggleFavorite(id) {
    if (!getArtwork(id)) return;
    if (isFavorite(id)) workspace.favorites = workspace.favorites.filter(value => value !== id);
    else workspace.favorites.push(id);
    const saved = persist();
    notify(saved ? (isFavorite(id) ? '已放进你的灵感收藏' : '已取消收藏') : '已更新本次收藏，但当前浏览器无法保存。', saved ? 'success' : 'warning');
  }
  function openArtwork(id) { if (getArtwork(id)) { state.selectedId = id; state.modal = 'artwork'; } }
  function closeModal() { state.modal = null; }
  function useArtwork(id) {
    const artwork = getArtwork(id);
    if (!artwork || state.busy) return;
    Object.assign(state.form, { prompt: artwork.prompt, style: artwork.category,
      ratio: ['1:1', '3:4', '4:3', '16:9'].includes(artwork.ratio) ? artwork.ratio : '3:4' });
    state.error = ''; closeModal(); navigate('create');
  }
  function chooseStyle(style) {
    const artwork = artworks.find(item => item.category === style);
    if (artwork) useArtwork(artwork.id);
  }
  function beginFromHero() {
    if (state.heroPrompt.trim()) state.form.prompt = state.heroPrompt.trim().slice(0, 1200);
    navigate('create');
  }
  function randomIdea() {
    if (state.busy) return;
    const candidates = artworks.filter(item => item.prompt !== state.form.prompt);
    const artwork = candidates[Math.floor(Math.random() * candidates.length)];
    Object.assign(state.form, { prompt: artwork.prompt, style: artwork.category });
    state.error = '';
  }
  function addDetail(detail) {
    if (state.busy || state.form.prompt.includes(detail)) return;
    const next = `${state.form.prompt.trim()}${state.form.prompt.trim() ? '，' : ''}${detail}`;
    if (next.length > 1200) { notify('描述最多 1200 字，请先精简一下。', 'warning'); return; }
    state.form.prompt = next; state.error = '';
  }
  function resetForm() {
    if (state.busy) return;
    Object.assign(state.form, defaultForm()); state.advanced = false; state.error = ''; state.result = null;
  }
  async function generate() {
    if (state.busy || disposed) return null;
    let request;
    try { request = validateRequest({ ...state.form }); }
    catch (error) { state.error = error.message; return null; }
    controller = new AbortController(); state.busy = true; state.error = '';
    try {
      const record = await generator(request, { signal: controller.signal });
      if (disposed) return null;
      state.result = record; state.resultIndex = 0;
      workspace.history.unshift(record); workspace.history = workspace.history.slice(0, 50);
      const saved = persist();
      notify(saved ? '示例预览已就绪，创作设置已保存。' : '示例预览已就绪，但当前浏览器无法保存记录。', saved ? 'success' : 'warning');
      return record;
    } catch (error) {
      if (error.name === 'AbortError') notify('已取消本次示例预览');
      else state.error = '预览没有完成，请稍后重试。';
      return null;
    } finally { state.busy = false; controller = null; }
  }
  function cancelGeneration() { controller?.abort(); }
  function restoreRecord(record, showPreview = false) {
    if (!record || state.busy) return;
    Object.assign(state.form, { prompt: record.prompt, style: record.style, ratio: record.ratio, count: record.count, negativePrompt: record.negativePrompt || '' });
    state.error = ''; state.result = showPreview ? record : null; state.resultIndex = 0; navigate('create');
  }
  function removeRecord(id) {
    const index = workspace.history.findIndex(record => record.id === id);
    if (index < 0) return;
    const [record] = workspace.history.splice(index, 1);
    const saved = persist();
    notify(saved ? '创作记录已移除' : '已移除本次记录，但浏览器无法保存。', saved ? 'success' : 'warning', {
      label: '撤销', run: () => {
        if (!workspace.history.some(item => item.id === id)) workspace.history.splice(index, 0, record);
        persist(); notify('创作记录已恢复');
      },
    });
  }
  async function copyPrompt(artwork) {
    if (!artwork) return;
    try { await navigator.clipboard.writeText(artwork.prompt); notify('画面描述已复制'); }
    catch { notify('当前浏览器未允许复制，请选择描述手动复制。', 'warning'); }
  }
  function downloadArtwork(artwork) {
    if (!artwork) return;
    const anchor = document.createElement('a');
    anchor.href = artwork.image; anchor.download = `映想-示例-${artwork.id}.png`;
    document.body.append(anchor); anchor.click(); anchor.remove(); notify('正在下载示例原图');
  }
  function dispose() { disposed = true; controller?.abort(); clearTimeout(toastTimer); }
  return { state, workspace, visibleArtworks, visibleHistory, selectedArtwork, resultArtwork,
    navigate, updateQuery, isFavorite, toggleFavorite, openArtwork, closeModal, useArtwork,
    chooseStyle, beginFromHero, randomIdea, addDetail, resetForm, generate, cancelGeneration,
    restoreRecord, removeRecord, copyPrompt, downloadArtwork, notify, dispose };
}

export function provideStudio() {
  let storage;
  try { storage = window.localStorage; } catch { storage = null; }
  const studio = createStudio({ storage, initialPage: location.hash.slice(1) });
  const onHashChange = () => { const page = location.hash.slice(1); if (pages.includes(page) && page !== studio.state.page) studio.navigate(page); };
  window.addEventListener('hashchange', onHashChange);
  const stop = watch(() => studio.state.page, page => {
    if (location.hash !== `#${page}`) location.hash = page;
    window.scrollTo({ top: 0, behavior: 'instant' });
  });
  onBeforeUnmount(() => { stop(); window.removeEventListener('hashchange', onHashChange); studio.dispose(); });
  provide(studioKey, studio);
  return studio;
}
export function useStudio() {
  const studio = inject(studioKey);
  if (!studio) throw new Error('Studio context is not provided.');
  return studio;
}
