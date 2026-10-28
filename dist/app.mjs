import { artworks, styles, getArtwork, styleLabel, filterArtworks } from './lib/data.mjs';
import { loadWorkspace, saveWorkspace } from './lib/storage.mjs';
import { generateDemo, validateRequest } from './lib/generation.mjs';

const $ = (selector, parent = document) => parent.querySelector(selector);
const escape = value => String(value ?? '').replace(/[&<>"']/g, char => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char]));
const iconPaths = {
  compass: '<circle cx="12" cy="12" r="8"/><path d="m16 8-2.5 5.5L8 16l2.5-5.5z"/>',
  sparkles: '<path d="m12 3 2.6 6.4L21 12l-6.4 2.6L12 21l-2.6-6.4L3 12l6.4-2.6zM20 2v4M18 4h4"/>',
  grid: '<rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="3" width="7" height="7" rx="2"/><rect x="3" y="14" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/>',
  heart: '<path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.7l-1.1-1.1a5.5 5.5 0 0 0-7.8 7.8L12 21l8.8-8.6a5.5 5.5 0 0 0 0-7.8z"/>',
  search: '<circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 4.5 4.5"/>',
  plus: '<path d="M12 4v16M4 12h16"/>',
  arrow: '<path d="M4 12h16m-6-6 6 6-6 6"/>',
  diagonal: '<path d="M6 18 18 6M6 6h12v12"/>',
  download: '<path d="M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4"/>',
  camera: '<path d="M4 6h4l2-3h4l2 3h4v14H4z"/><circle cx="12" cy="12.5" r="4"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 1v3m0 16v3M1 12h3m16 0h3M4.2 4.2l2.1 2.1m11.4 11.4 2.1 2.1M4.2 19.8l2.1-2.1M17.7 6.3l2.1-2.1"/>',
  architecture: '<path d="M4 21V9l8-6 8 6v12M9 21v-6a3 3 0 0 1 6 0v6M2 21h20"/>',
  help: '<circle cx="12" cy="12" r="9"/><path d="M9 9a3 3 0 0 1 6 0c0 2-3 2-3 4m0 3h.01"/>',
  close: '<path d="m6 6 12 12M6 18 18 6"/>',
  copy: '<rect x="8" y="8" width="12" height="13" rx="2"/><path d="M16 8V3H3v13h5"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 6v6l4 2"/>',
  settings: '<path d="M4 7h16M4 17h16"/><circle cx="8" cy="7" r="3"/><circle cx="16" cy="17" r="3"/>',
  chevron: '<path d="m8 5 7 7-7 7"/>',
  image: '<rect x="3" y="3" width="18" height="18" rx="4"/><circle cx="8" cy="8" r="1.5"/><path d="m3 17 6-6 4 4 3-3 5 5"/>',
  refresh: '<path d="M20 7v5h-5M4 17v-5h5"/><path d="M6 6a8 8 0 0 1 13 2M5 16a8 8 0 0 0 13 2"/>',
  trash: '<path d="M4 6h16M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7"/>',
  check: '<path d="m5 12 4 4L19 6"/>'
};
function icon(name, className = '') { return `<svg class="icon ${className}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${iconPaths[name] || iconPaths.sparkles}</svg>`; }

let localStore;
try { localStore = window.localStorage; } catch { localStore = null; }
const workspace = loadWorkspace(localStore);
const state = {
  page: ['explore', 'create', 'history', 'favorites'].includes(location.hash.slice(1)) ? location.hash.slice(1) : 'explore',
  category: 'all', query: '', sort: 'default', prompt: '', style: 'photo', ratio: '3:4', count: 1,
  negativePrompt: '', advanced: false, busy: false, result: null, selectedResult: 0, error: ''
};
let controller;
let toastTimer;
let modalArtworkId = null;

function toast(message) {
  $('#toast').textContent = message;
  $('#toast').classList.add('visible');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => $('#toast').classList.remove('visible'), 3500);
}
function persist() { if (!saveWorkspace(localStore, workspace)) toast('当前浏览器无法保存记录，本次操作仍可继续。'); }
function liked(id) { return workspace.favorites.includes(id); }

$('#app').innerHTML = `
  <aside class="sidebar" aria-label="主导航">
    <a class="brand" href="#explore" aria-label="映想首页"><img src="./assets/favicon.svg" width="37" height="37" alt=""><span>映想<small>IMAGE STUDIO</small></span></a>
    <button class="primary sidebar-create" data-action="navigate" data-page="create" aria-label="开启创作" title="开启创作">${icon('plus')}<span>开启创作</span></button>
    <nav>
      <button class="nav-item" data-action="navigate" data-page="explore" aria-label="发现灵感" title="发现灵感">${icon('compass')}<span>发现灵感</span><span class="nav-dot"></span></button>
      <button class="nav-item" data-action="navigate" data-page="create" aria-label="创作工作台" title="创作工作台">${icon('sparkles')}<span>创作工作台</span></button>
      <p class="nav-label">我的空间</p>
      <button class="nav-item" data-action="navigate" data-page="history" aria-label="创作记录" title="创作记录">${icon('grid')}<span>创作记录</span><small id="history-count">0</small></button>
      <button class="nav-item" data-action="navigate" data-page="favorites" aria-label="我的收藏" title="我的收藏">${icon('heart')}<span>我的收藏</span><small id="favorite-count">0</small></button>
    </nav>
    <div class="sidebar-bottom">
      <div class="sidebar-note">想象力，<br>是你的超能力。<span>MAKE SOMETHING YOURS.</span><i>✳</i></div>
      <button class="nav-item" data-action="help" aria-label="使用指南" title="使用指南">${icon('help')}<span>使用指南</span>${icon('diagonal')}</button>
      <div class="sidebar-footer"><span>映想 v0.01</span><span>用灵感创造</span></div>
    </div>
  </aside>
  <div class="app-body">
    <header class="topbar">
      <div class="breadcrumb"><span class="desktop-only">工作室</span><span class="desktop-only">/</span><strong id="page-name">发现灵感</strong></div>
      <div class="header-actions"><label class="search">${icon('search')}<input id="global-search" type="search" placeholder="搜一搜，发现新的灵感" aria-label="搜索灵感作品"></label><button class="mode-badge" data-action="help"><span></span>示例体验</button><button class="avatar" data-action="help" aria-label="查看当前体验空间">我</button></div>
    </header>
    <main id="main" tabindex="-1"></main>
    <footer class="page-footer"><span>映想 · 每一个想法，都值得被看见。</span><span>由想象力驱动 <span aria-hidden="true">✳</span></span></footer>
  </div>`;

function artworkCard(item, index = 0) {
  return `<article class="art-card" style="--card-delay:${index * 60}ms">
    <div class="art-image" style="background:${item.color};aspect-ratio:${item.ratio.replace(':', '/')}">
      <button class="art-open" data-action="detail" data-id="${item.id}" aria-label="查看${escape(item.title)}"><img src="${item.image}" alt="${escape(item.title)}" ${index > 1 ? 'loading="lazy"' : ''} width="900" height="1200"></button>
      <span class="art-tag">${escape(item.tag)}</span>
      <button class="like-button ${liked(item.id) ? 'is-liked' : ''}" data-action="favorite" data-id="${item.id}" aria-label="${liked(item.id) ? '取消收藏' : '收藏'}${escape(item.title)}" aria-pressed="${liked(item.id)}">${icon('heart')}</button>
      <button class="art-use" data-action="use" data-id="${item.id}">${icon('sparkles')} 使用描述 ${icon('arrow')}</button>
    </div>
    <div class="art-caption"><button data-action="detail" data-id="${item.id}">${escape(item.title)}</button><span>${styleLabel(item.category)}<i>·</i>AI 示例</span></div>
  </article>`;
}

function emptyState(title, description, action = 'create', label = '开启创作') {
  return `<div class="empty-state"><div class="empty-icon">${icon(action === 'reset-search' ? 'search' : 'image')}</div><h2>${title}</h2><p>${description}</p><button class="primary" data-action="${action === 'create' ? 'navigate' : action}" ${action === 'create' ? 'data-page="create"' : ''}>${label} ${icon('arrow')}</button></div>`;
}

function galleryMarkup() {
  const favoriteIds = state.page === 'favorites' ? workspace.favorites : null;
  let items = filterArtworks({ category: state.category, query: state.query, favoriteIds });
  if (state.sort === 'name') items = [...items].sort((a, b) => a.title.localeCompare(b.title, 'zh-CN'));
  if (!items.length) return emptyState(state.page === 'favorites' && !workspace.favorites.length ? '把心动的灵感，留在这里' : '还没有找到这样的灵感', state.page === 'favorites' && !workspace.favorites.length ? '点击作品右上角的爱心，建立你的灵感收藏。' : '换个关键词，或试试其他风格。', 'reset-search', '浏览全部灵感');
  return `<div class="gallery-grid">${items.map(artworkCard).join('')}</div>`;
}

function exploreView() {
  const isFavorites = state.page === 'favorites';
  return `<div class="explore-page page-enter">
    ${!isFavorites ? `<section class="hero-grid" aria-label="开始探索">
      <div class="hero-main"><div class="hero-copy"><div class="eyebrow"><span></span>让灵感自由生长</div><h1>让想象，<br>在这里<span>成像。</span></h1><p>从一句描述开始，探索画面的无限可能。</p><button class="dark-button" data-action="navigate" data-page="create">开始我的创作 ${icon('diagonal')}</button></div><div class="hero-art"><img src="./assets/architecture.png" alt="珊瑚橘色拱门通向地中海的 AI 示例作品" width="1122" height="1402"><span class="floating-label">A LITTLE IMAGINATION<br><strong>GOES A LONG WAY.</strong></span></div><span class="hero-star" aria-hidden="true">✳</span></div>
      <button class="hero-feature" data-action="use" data-id="jellyfish"><img src="./assets/jellyfish.png" alt="深海发光水母的 AI 示例作品" width="1086" height="1448"><span class="feature-top">本期灵感 <span>01 / 04</span></span><span class="feature-copy"><small>向未知，再走一步</small><strong>潜入你的<br>想象深处。</strong><span>探索梦境艺术 ${icon('diagonal')}</span></span></button>
    </section>
    <section class="style-section" aria-label="探索创作风格"><div class="section-eyebrow">选一种风格，打开一个世界</div><div class="style-grid">${styles.filter(s => s.id !== 'all').map(style => `<button class="style-card" data-action="pick-style" data-style="${style.id}"><span class="style-icon" style="background:${style.color}">${icon(style.symbol)}</span><span><strong>${style.label}</strong><small>${style.description}</small></span>${icon('chevron')}</button>`).join('')}</div></section>` : `<div class="page-heading"><div><span class="eyebrow">YOUR INSPIRATION BOARD</span><h1>我的收藏<span class="heading-dot">.</span></h1><p>收集喜欢的画面，让下一次灵感有处可寻。</p></div><span class="soft-label">${workspace.favorites.length} 幅灵感</span></div>`}
    <section class="gallery-section" aria-labelledby="gallery-title"><div class="section-title"><h2 id="gallery-title">${isFavorites ? '收藏的灵感' : '灵感广场'}<span>${isFavorites ? 'YOUR COLLECTION' : 'THE INSPIRATION GALLERY'}</span></h2><span class="muted small">${isFavorites ? '仅保存在当前浏览器' : '精选 AI 示例作品'}</span></div>
      <div class="gallery-toolbar"><div class="filter-list" aria-label="作品风格筛选">${styles.map(style => `<button data-action="filter" data-category="${style.id}" class="filter ${state.category === style.id ? 'active' : ''}" aria-pressed="${state.category === style.id}">${style.label}</button>`).join('')}</div><label class="sort-label"><span class="sr-only">作品排序</span><select id="sort-select"><option value="default" ${state.sort === 'default' ? 'selected' : ''}>精选推荐</option><option value="name" ${state.sort === 'name' ? 'selected' : ''}>按名称排序</option></select></label></div>
      <div id="gallery-results">${galleryMarkup()}</div>
    </section>
    ${!isFavorites ? `<div class="bottom-invitation"><span class="invitation-star" aria-hidden="true">✳</span><div><h3>下一幅画面，来自你的想象。</h3><p>让一个小小的念头，变成看得见的美好。</p></div><button class="text-button" data-action="navigate" data-page="create">去创作 ${icon('arrow')}</button></div>` : ''}
  </div>`;
}

function resultMarkup() {
  if (state.busy) return `<div class="generating"><div class="generating-orbit"><span>✳</span></div><h3>正在准备你的示例预览</h3><p>给灵感一点点时间。</p><div class="progress-track"><span></span></div><button class="text-button" data-action="cancel">取消预览</button></div>`;
  if (!state.result) return `<div class="preview-empty"><div class="preview-stack"><img src="./assets/forest.png" alt="森林小屋示例"><img src="./assets/astronaut.png" alt="宇航员花海示例"><span>✳</span></div><h2>你的灵感，值得被看见</h2><p>在左侧写下画面描述，开启一次创作体验。</p><button class="text-button" data-action="random">${icon('sparkles')} 试试一个灵感</button></div>`;
  const item = getArtwork(state.result.imageIds[state.selectedResult]);
  return `<div class="result-display"><div class="result-image-wrap" style="--preview-ratio:${state.result.ratio.replace(':', '/')}"><img src="${item.image}" alt="示例预览：${escape(item.title)}"><span class="result-badge">示例预览</span></div>
    <div class="result-actions"><div><strong>${escape(item.title)}</strong><span>${state.selectedResult + 1} / ${state.result.imageIds.length} 张 · ${styleLabel(item.category)}</span></div><div><button class="icon-button ${liked(item.id) ? 'is-liked' : ''}" data-action="favorite" data-id="${item.id}" aria-label="${liked(item.id) ? '取消收藏' : '收藏'}当前示例" aria-pressed="${liked(item.id)}">${icon('heart')}</button><button class="icon-button" data-action="download" data-id="${item.id}" aria-label="下载当前示例原图">${icon('download')}</button></div></div>
    ${state.result.imageIds.length > 1 ? `<div class="result-thumbnails">${state.result.imageIds.map((id, index) => `<button class="${state.selectedResult === index ? 'active' : ''}" data-action="select-result" data-index="${index}" aria-label="查看第 ${index + 1} 张示例" aria-pressed="${state.selectedResult === index}"><img src="${getArtwork(id).image}" alt=""></button>`).join('')}</div>` : ''}
    <p class="result-disclaimer">当前展示预设示例，未根据你的描述生成新图片。画幅仅用于预览，下载保留原图尺寸。</p></div>`;
}

function createView() {
  return `<div class="create-page page-enter"><div class="page-heading compact"><div><span class="eyebrow">A SPACE FOR YOUR IMAGINATION</span><h1>把脑海里的画面，带到眼前<span class="heading-dot">.</span></h1><p>写下一个想法，让创作从这里开始。</p></div><span class="soft-label">文生图</span></div>
    <div class="workspace-grid"><section class="control-panel" aria-labelledby="controls-heading"><div class="panel-heading"><h2 id="controls-heading">创作设置</h2><button class="icon-button" data-action="reset-form" aria-label="重置创作设置" ${state.busy ? 'disabled' : ''}>${icon('refresh')}</button></div>
      <form id="generation-form"><fieldset ${state.busy ? 'disabled' : ''}>
        <div class="form-label"><label for="prompt">画面描述 <span>*</span></label><button class="text-button" type="button" data-action="random">${icon('sparkles')} 来点灵感</button></div>
        <div class="prompt-wrap"><textarea id="prompt" name="prompt" placeholder="试着描述：画面里有什么？是什么风格？光线和氛围如何？" maxlength="1200" required aria-describedby="prompt-count">${escape(state.prompt)}</textarea><span id="prompt-count">${state.prompt.length} / 1200</span></div>
        <div class="field-heading"><label for="model">生成模式</label><span class="tiny-label">当前体验</span></div><div class="model-select">${icon('sparkles')}<select id="model" aria-label="生成模式"><option>映想 · 示例体验</option></select><span>DEMO</span></div>
        <div class="field-heading"><span id="style-label">画面风格</span></div><div class="style-options" role="group" aria-labelledby="style-label">${styles.filter(s => s.id !== 'all').map(style => `<button type="button" data-action="set-style" data-style="${style.id}" class="style-option ${state.style === style.id ? 'selected' : ''}" aria-pressed="${state.style === style.id}">${icon(style.symbol)}${style.label}</button>`).join('')}</div>
        <div class="field-heading"><span id="ratio-label">画面比例</span></div><div class="ratio-options" role="group" aria-labelledby="ratio-label">${['1:1', '3:4', '4:3', '16:9'].map(ratio => `<button type="button" data-action="set-ratio" data-ratio="${ratio}" class="ratio-option ${state.ratio === ratio ? 'selected' : ''}" aria-pressed="${state.ratio === ratio}"><span class="ratio-shape" style="--shape-ratio:${ratio.replace(':', '/')}"></span>${ratio}</button>`).join('')}</div>
        <div class="field-heading"><span id="count-label">预览张数</span></div><div class="count-options" role="group" aria-labelledby="count-label">${[1, 2, 4].map(count => `<button type="button" data-action="set-count" data-count="${count}" class="${state.count === count ? 'selected' : ''}" aria-pressed="${state.count === count}">${count} 张</button>`).join('')}</div>
        <button type="button" class="advanced-toggle" data-action="advanced" aria-expanded="${state.advanced}">${icon('settings')} 更多描述 ${icon('chevron')}</button>${state.advanced ? `<label class="negative-label" for="negative-prompt">不希望出现的内容</label><textarea id="negative-prompt" class="negative-input" maxlength="400" placeholder="例如：模糊、杂乱的背景、文字">${escape(state.negativePrompt)}</textarea><p class="field-note">此项仅记录设置，接入生成服务后生效。</p>` : ''}
        <p class="form-error" role="alert">${escape(state.error)}</p><button class="primary generate-button" type="submit">${icon('sparkles')} ${state.busy ? '正在准备示例…' : '开始生成'} ${icon('arrow')}</button><p class="demo-note"><span></span>示例模式 · 展示预设图片，无需付费</p>
      </fieldset></form></section>
      <section class="preview-panel" aria-labelledby="preview-heading"><div class="panel-heading"><h2 id="preview-heading">创作预览 <span>PREVIEW</span></h2><span class="muted small">${state.result && !state.busy ? '已保存到创作记录' : '灵感即将发生'}</span></div><div id="preview-content" aria-live="polite">${resultMarkup()}</div></section>
    </div></div>`;
}

function historyView() {
  const records = workspace.history.filter(record => !state.query || record.prompt.toLocaleLowerCase().includes(state.query.trim().toLocaleLowerCase()));
  return `<div class="history-page page-enter"><div class="page-heading"><div><span class="eyebrow">YOUR CREATIVE JOURNEY</span><h1>每一步灵感，都有迹可循<span class="heading-dot">.</span></h1><p>这里记录你在当前浏览器中的示例创作。</p></div><button class="outline-button" data-action="navigate" data-page="create">${icon('plus')} 新的创作</button></div>
    ${records.length ? `<div class="history-list">${records.map(record => `<article class="history-card"><div class="history-image"><img src="${getArtwork(record.imageIds[0])?.image || artworks[0].image}" alt="本次记录的预设示例" loading="lazy"><span>示例预览</span></div><div class="history-body"><div class="history-meta"><span>${icon('clock')} ${new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(record.createdAt))}</span><button class="icon-button" data-action="delete-record" data-id="${escape(record.id)}" aria-label="删除这条创作记录">${icon('trash')}</button></div><h2>${escape(record.prompt)}</h2><div class="history-tags"><span>${styleLabel(record.style)}</span><span>预览画幅 ${escape(record.ratio)}</span><span>${record.imageIds.length} 张示例</span></div><p>记录的描述与预设示例画面可能不同。</p><div class="history-buttons"><button class="outline-button" data-action="reuse-record" data-id="${escape(record.id)}">${icon('refresh')} 复用设置</button><button class="text-button" data-action="view-record" data-id="${escape(record.id)}">查看预览 ${icon('arrow')}</button></div></div></article>`).join('')}</div>` : emptyState(workspace.history.length ? '没有找到这条创作记录' : '第一段创作旅程，从现在开始', workspace.history.length ? '试试其他关键词，或开始一次新的创作。' : '完成一次示例体验，描述和设置就会留在这里。')}
  </div>`;
}

function updateCounts() { $('#history-count').textContent = workspace.history.length; $('#favorite-count').textContent = workspace.favorites.length; }
function renderPage() {
  $('#page-name').textContent = ({ explore: '发现灵感', create: '创作工作台', history: '创作记录', favorites: '我的收藏' })[state.page];
  document.querySelectorAll('.nav-item[data-page]').forEach(item => { const active = item.dataset.page === state.page; item.classList.toggle('active', active); if (active) item.setAttribute('aria-current', 'page'); else item.removeAttribute('aria-current'); });
  $('#main').innerHTML = state.page === 'create' ? createView() : state.page === 'history' ? historyView() : exploreView();
  updateCounts();
}
function navigate(page) { if (!['explore', 'create', 'history', 'favorites'].includes(page)) return; state.page = page; state.query = ''; state.category = 'all'; $('#global-search').value = ''; if (location.hash !== `#${page}`) history.replaceState(null, '', `#${page}`); renderPage(); window.scrollTo({ top: 0 }); }
function useArtwork(id) { const item = getArtwork(id); if (!item) return; state.prompt = item.prompt; state.style = item.category; state.ratio = ['3:4', '1:1', '4:3', '16:9'].includes(item.ratio) ? item.ratio : '3:4'; state.error = ''; $('#detail-dialog').close(); navigate('create'); }
function openDetail(id) {
  const item = getArtwork(id); if (!item) return;
  modalArtworkId = id;
  $('#detail-dialog').innerHTML = `<div class="art-detail"><div class="detail-image"><img src="${item.image}" alt="${escape(item.title)}"></div><div class="detail-copy"><div class="detail-top"><span class="soft-label">AI 示例作品</span><button class="icon-button" data-action="close-dialog" aria-label="关闭作品详情">${icon('close')}</button></div><span class="eyebrow">A MOMENT OF INSPIRATION</span><h2 id="dialog-title">${escape(item.title)}</h2><p class="muted small">${styleLabel(item.category)} · ${item.ratio}</p><div class="detail-prompt"><div>画面描述<button class="icon-button" data-action="copy" data-id="${id}" aria-label="复制画面描述">${icon('copy')}</button></div><p>${escape(item.prompt)}</p></div><p class="detail-disclaimer">此作品已预先制作，用于展示风格与交互体验。</p><div class="detail-buttons"><button class="primary" data-action="use" data-id="${id}">${icon('sparkles')} 使用这段描述</button><button class="outline-button ${liked(id) ? 'is-liked' : ''}" data-action="favorite" data-id="${id}" aria-pressed="${liked(id)}">${icon('heart')} ${liked(id) ? '已收藏' : '收藏'}</button><button class="outline-button" data-action="download" data-id="${id}">${icon('download')} 下载原图</button></div></div></div>`;
  if (!$('#detail-dialog').open) $('#detail-dialog').showModal();
}
function openHelp() {
  modalArtworkId = null;
  $('#detail-dialog').innerHTML = `<div class="help-dialog"><div class="detail-top"><span class="soft-label">欢迎来到映想</span><button class="icon-button" data-action="close-dialog" aria-label="关闭使用指南">${icon('close')}</button></div><img class="help-logo" src="./assets/favicon.svg" width="52" height="52" alt=""><h2 id="dialog-title">让想象，在这里成像。</h2><p>当前版本提供完整的示例体验，帮助你探索文生图的创作流程。</p><ol><li><strong>发现灵感</strong><span>浏览示例作品，点击爱心收藏，或复用喜欢的画面描述。</span></li><li><strong>尝试创作</strong><span>输入描述、选择风格与画幅，体验示例预览。</span></li><li><strong>留住想法</strong><span>创作记录与收藏保存在当前浏览器，可下载示例原图。</span></li></ol><div class="help-note">生成服务尚未连接。目前展示的是预设示例，描述与高级设置不会用于生成新图片；记录暂不跨设备同步。</div><button class="primary" data-action="help-create">开始体验 ${icon('arrow')}</button></div>`;
  $('#detail-dialog').showModal();
}

document.addEventListener('click', async event => {
  const button = event.target.closest('[data-action]');
  if (!button || button.disabled) return;
  const { action, id } = button.dataset;
  if (action === 'navigate') navigate(button.dataset.page);
  if (action === 'detail') openDetail(id);
  if (action === 'close-dialog') $('#detail-dialog').close();
  if (action === 'help') openHelp();
  if (action === 'help-create') { $('#detail-dialog').close(); navigate('create'); }
  if (action === 'use') useArtwork(id);
  if (action === 'filter') { state.category = button.dataset.category; renderPage(); }
  if (action === 'pick-style') { state.style = button.dataset.style; state.prompt = artworks.find(item => item.category === state.style)?.prompt || ''; navigate('create'); }
  if (action === 'favorite') {
    if (!getArtwork(id)) return;
    if (liked(id)) workspace.favorites = workspace.favorites.filter(value => value !== id); else workspace.favorites.push(id);
    persist(); renderPage();
    if ($('#detail-dialog').open && modalArtworkId) openDetail(modalArtworkId);
    toast(liked(id) ? '已加入你的灵感收藏' : '已取消收藏');
  }
  if (action === 'reset-search') { navigate('explore'); }
  if (action === 'set-style' && !state.busy) { state.style = button.dataset.style; renderPage(); }
  if (action === 'set-ratio' && !state.busy) { state.ratio = button.dataset.ratio; renderPage(); }
  if (action === 'set-count' && !state.busy) { state.count = Number(button.dataset.count); renderPage(); }
  if (action === 'advanced' && !state.busy) { state.advanced = !state.advanced; renderPage(); }
  if (action === 'random' && !state.busy) { const item = artworks[Math.floor(Math.random() * artworks.length)]; state.prompt = item.prompt; state.style = item.category; state.error = ''; if (state.page !== 'create') navigate('create'); else renderPage(); $('#prompt')?.focus(); }
  if (action === 'reset-form' && !state.busy) { Object.assign(state, { prompt: '', style: 'photo', ratio: '3:4', count: 1, negativePrompt: '', advanced: false, error: '' }); renderPage(); }
  if (action === 'select-result') { state.selectedResult = Number(button.dataset.index); $('#preview-content').innerHTML = resultMarkup(); }
  if (action === 'cancel') controller?.abort();
  if (action === 'delete-record') { workspace.history = workspace.history.filter(record => record.id !== id); persist(); renderPage(); toast('这条创作记录已删除'); }
  if (action === 'reuse-record' || action === 'view-record') {
    const record = workspace.history.find(record => record.id === id); if (!record) return;
    Object.assign(state, { prompt: record.prompt, style: record.style, ratio: record.ratio, count: record.count, negativePrompt: record.negativePrompt || '', error: '' });
    if (action === 'view-record') { state.result = record; state.selectedResult = 0; }
    navigate('create');
  }
  if (action === 'copy') {
    try { await navigator.clipboard.writeText(getArtwork(id).prompt); toast('画面描述已复制'); }
    catch { toast('复制暂不可用，请选择画面描述手动复制。'); }
  }
  if (action === 'download') {
    const item = getArtwork(id); if (!item) return;
    const anchor = document.createElement('a'); anchor.href = item.image; anchor.download = `映想-示例-${item.id}.png`; document.body.append(anchor); anchor.click(); anchor.remove();
    toast('正在下载示例原图');
  }
});

document.addEventListener('input', event => {
  if (event.target.id === 'prompt') { state.prompt = event.target.value; state.error = ''; $('#prompt-count').textContent = `${state.prompt.length} / 1200`; const error = $('.form-error'); if (error) error.textContent = ''; }
  if (event.target.id === 'negative-prompt') state.negativePrompt = event.target.value;
  if (event.target.id === 'global-search') {
    state.query = event.target.value;
    if (state.page === 'create') { state.page = 'explore'; state.category = 'all'; history.replaceState(null, '', '#explore'); }
    renderPage();
  }
});
document.addEventListener('change', event => { if (event.target.id === 'sort-select') { state.sort = event.target.value; $('#gallery-results').innerHTML = galleryMarkup(); } });
document.addEventListener('submit', async event => {
  if (event.target.id !== 'generation-form') return;
  event.preventDefault();
  if (state.busy) return;
  let request;
  try { request = validateRequest({ prompt: state.prompt, style: state.style, ratio: state.ratio, count: state.count, negativePrompt: state.negativePrompt }); }
  catch (error) { state.error = error.message; renderPage(); $('#prompt')?.focus(); return; }
  controller = new AbortController(); state.busy = true; state.error = ''; renderPage();
  try {
    const result = await generateDemo(request, { signal: controller.signal });
    state.result = result; state.selectedResult = 0;
    workspace.history.unshift(result); workspace.history = workspace.history.slice(0, 50); persist();
    toast('示例预览已准备好，描述和设置已记入创作记录');
  } catch (error) { if (error.name === 'AbortError') toast('已取消本次示例预览'); else state.error = '预览未能完成，请稍后重试。'; }
  finally { state.busy = false; controller = null; renderPage(); }
});
$('#detail-dialog').addEventListener('click', event => { if (event.target === $('#detail-dialog')) { const rect = event.target.getBoundingClientRect(); if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) event.target.close(); } });
window.addEventListener('hashchange', () => navigate(location.hash.slice(1)));
renderPage();
