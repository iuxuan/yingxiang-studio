<script setup>
import { computed } from 'vue';
import ArtworkCard from '../components/ArtworkCard.vue';
import StudioIcon from '../components/StudioIcon.vue';
import { useStudio } from '../composables/useStudio.mjs';
import { styles } from '../lib/data.mjs';
const { state, workspace, visibleArtworks, navigate, useArtwork, chooseStyle, beginFromHero } = useStudio();
const favorites = computed(() => state.page === 'favorites');
</script>

<template>
  <div class="explore-view view-enter">
    <template v-if="!favorites">
      <section class="hero-grid" aria-labelledby="hero-heading">
        <div class="hero-main">
          <div class="hero-copy"><span class="eyebrow"><i />IDEAS INTO IMAGES</span><h1 id="hero-heading">让想象，<br>成为<span class="hero-emphasis">作品<span class="hero-punctuation">。</span></span></h1><p class="hero-description">从一句描述开始，<br class="mobile-line">把脑海里的世界带到眼前。</p>
            <form class="hero-composer" @submit.prevent="beginFromHero"><label class="sr-only" for="hero-prompt">你想创作怎样的画面</label><StudioIcon name="sparkles" /><input id="hero-prompt" v-model="state.heroPrompt" maxlength="1200" placeholder="你想看见怎样的画面？"><button type="submit" aria-label="用首页描述开始创作"><StudioIcon name="arrow" /></button></form>
            <div class="hero-suggestions"><span>试试灵感</span><button @click="useArtwork('forest')">森林里的家<StudioIcon name="diagonal" /></button><button @click="useArtwork('astronaut')">宇宙来信<StudioIcon name="diagonal" /></button></div>
          </div>
          <div class="hero-visual" aria-hidden="true"><div class="hero-ring" /><div class="hero-polaroid polaroid-back"><img src="/assets/architecture.png" alt=""><span>SUMMER, REIMAGINED.</span></div><div class="hero-polaroid polaroid-front"><img src="/assets/forest.png" alt=""><div><span>在想象里，安一个家。</span><StudioIcon name="sparkles" /></div></div><span class="hero-flower">✳</span><div class="hero-image-label"><span class="label-dot" />一切，从一个想法开始</div></div>
          <span class="hero-caption">YOUR IMAGINATION. YOUR CREATION.</span>
        </div>
        <button class="featured-story" @click="useArtwork('jellyfish')"><img src="/assets/jellyfish.png" alt="梦境艺术示例：深海中发光的水母"><span class="feature-top"><span class="micro-label">THE CREATIVE EDIT</span><span>01—04</span></span><span class="feature-bottom"><span class="feature-kicker">本期灵感 · 深海梦游</span><strong>想象深处，<br>自有微光。</strong><span class="feature-cta">探索梦境艺术<span class="round-arrow"><StudioIcon name="diagonal" /></span></span></span></button>
      </section>
      <section class="style-section" aria-label="选择创作风格"><div class="section-mini-title"><span>找到你的表达方式</span><span class="micro-label">CHOOSE YOUR MOOD</span></div><div class="style-grid"><button v-for="style in styles.slice(1)" :key="style.id" class="style-tile" @click="chooseStyle(style.id)"><span class="style-icon" :style="{ background: style.color }"><StudioIcon :name="style.symbol" /></span><span class="style-tile-copy"><strong>{{ style.label }}</strong><small>{{ style.description }}</small></span><StudioIcon class="style-arrow" name="diagonal" /></button></div></section>
    </template>
    <div v-else class="view-heading collection-heading"><div><span class="eyebrow">YOUR PERSONAL MOODBOARD</span><h1>留住每一次心动<span>.</span></h1><p>喜欢的画面，会成为下一次创作的起点。</p></div><span class="collection-total"><strong>{{ workspace.favorites.length.toString().padStart(2, '0') }}</strong>幅灵感收藏</span></div>

    <section class="gallery-section" aria-labelledby="gallery-heading"><div class="section-heading"><div><div class="gallery-title-line"><h2 id="gallery-heading">{{ favorites ? '我的灵感收藏' : '灵感精选' }}<span class="section-star" aria-hidden="true">✳</span></h2><span class="micro-label">{{ favorites ? 'THE COLLECTION' : 'CURATED FOR YOUR IMAGINATION' }}</span></div><p>{{ favorites ? '仅保存在当前浏览器，随时回来寻找灵感。' : '从喜欢的画面出发，发现属于自己的创作方向。' }}</p></div><span class="section-counter">{{ visibleArtworks.length.toString().padStart(2, '0') }}<span>幅{{ favorites ? '收藏' : '精选示例' }}</span></span></div>
      <div class="gallery-toolbar"><div class="filter-pills" role="group" aria-label="作品风格筛选"><button v-for="style in styles" :key="style.id" :class="['filter-pill', { active: state.category === style.id }]" :aria-pressed="state.category === style.id" @click="state.category = style.id"><StudioIcon v-if="style.id === 'all'" name="grid" />{{ style.label }}</button></div><div class="gallery-controls"><label class="sort-control"><StudioIcon name="settings" /><span class="sr-only">作品排序</span><select v-model="state.sort" aria-label="作品排序"><option value="curated">精选推荐</option><option value="name">按名称排序</option></select></label><div class="density-switch" role="group" aria-label="画廊布局"><button :class="{ active: state.density === 'comfortable' }" aria-label="舒适画廊布局" :aria-pressed="state.density === 'comfortable'" @click="state.density = 'comfortable'"><StudioIcon name="layout" /></button><button :class="{ active: state.density === 'compact' }" aria-label="紧凑画廊布局" :aria-pressed="state.density === 'compact'" @click="state.density = 'compact'"><StudioIcon name="grid" /></button></div></div></div>
      <TransitionGroup v-if="visibleArtworks.length" name="gallery" tag="div" :class="['gallery-grid', { compact: state.density === 'compact' }]"><ArtworkCard v-for="(artwork, index) in visibleArtworks" :key="artwork.id" :artwork="artwork" :index="index" /></TransitionGroup>
      <div v-else class="empty-state"><span class="empty-icon"><StudioIcon :name="favorites && !workspace.favorites.length ? 'heart' : 'search'" /></span><span class="eyebrow">A LITTLE SPACE FOR INSPIRATION</span><h3>{{ favorites && !workspace.favorites.length ? '为下一次灵感，留一个位置' : '换个方向，也许会有新发现' }}</h3><p>{{ favorites && !workspace.favorites.length ? '点击作品上的爱心，把喜欢的画面收藏在这里。' : '暂时没有匹配的画面，试试其他关键词或风格。' }}</p><button class="button button-dark" @click="navigate('explore')">浏览全部灵感<StudioIcon name="arrow" /></button></div>
    </section>
    <section v-if="!favorites" class="creative-invitation"><div class="invitation-mark" aria-hidden="true">✳</div><div><span class="micro-label">THE NEXT ONE COULD BE YOURS</span><h2>下一幅好作品，从你的想法开始。</h2></div><button class="button button-outline" @click="navigate('create')">去创作<StudioIcon name="diagonal" /></button></section>
  </div>
</template>
