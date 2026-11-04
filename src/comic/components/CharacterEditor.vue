<script setup lang="ts">
import { computed, ref } from 'vue';
import type { Character, ComicDraft } from '../draft.ts';
import AssetTile from './AssetTile.vue';
import CharacterAnchor from './CharacterAnchor.vue';
import Icon from './WorkbenchIcon.vue';
import LocalReferencePreview from './LocalReferencePreview.vue';
const props = defineProps<{ character: Character; index: number; draft: ComicDraft; projectSaved: boolean }>();
const emit = defineEmits<{ reference: [index: number]; next: [] }>();
const tab = ref('core');
const campusLead = computed(() => props.draft.samplePreset === 'campus-club' && props.index === 0);
const tabs = [{ id: 'core', label: '核心设定' }, { id: 'appearance', label: '外观与造型' }, { id: 'relations', label: '角色关系' }, { id: 'notes', label: '制作备注' }];
const details = computed(() => props.character.details!);
const partner = computed(() => props.draft.characters[props.index === 0 ? 1 : 0]!);
const sharedPanels = computed(() => props.draft.panels.filter(p => p.characterIds.includes(props.character.id) && p.characterIds.includes(partner.value.id)).length);
const traits = computed(() => props.character.traits.split(/[、，,]/).filter(Boolean).slice(0, 5));
const traitsInput = ref<HTMLInputElement | null>(null);
function editTraits() { tab.value = 'appearance'; setTimeout(() => traitsInput.value?.focus(), 0); }
</script>
<template>
  <section class="character-detail" aria-label="角色详情编辑">
    <header class="character-identity">
      <button class="identity-portrait" :aria-label="`查看${character.name}的预设头像`" @click="emit('reference', index * 4)"><AssetTile :campus="draft.samplePreset === 'campus-club'" :index="index * 4" :label="`${character.name}的预设样例头像`" portrait /><span>样例造型</span></button>
      <div class="identity-copy"><div class="identity-title"><h1>{{ character.name || '未命名角色' }}</h1><span class="orange-tag">{{ index === 0 ? '主角' : '重要伙伴' }}</span><span class="character-code">C00{{ index + 1 }}</span></div><p class="identity-meta">{{ details.occupation || '身份待设定' }}<span>／</span>{{ details.age ? `${details.age} 岁` : '年龄未设定' }}<span>／</span>{{ details.gender }}</p><p class="identity-description">{{ character.appearance || '描写角色的外观，让每个镜头里的 TA 都有迹可循。' }}</p><div class="trait-chips"><span v-for="trait in traits" :key="trait">{{ trait }}</span><button class="square-button" aria-label="编辑角色特征" @click="editTraits"><Icon name="plus" :size="14" /></button></div></div>
    </header>
    <nav class="editor-tabs" aria-label="角色设定分类"><button v-for="item in tabs" :key="item.id" :aria-pressed="tab === item.id" :class="{ active: tab === item.id }" @click="tab = item.id">{{ item.label }}</button></nav>
    <div class="character-tab-content">
    <CharacterAnchor :character="character" :project-id="draft.id" :campus-lead="campusLead" @configure="tab = 'appearance'" />

      <div v-if="tab === 'core'" class="character-core-grid">
        <div class="core-form"><h2>基础信息</h2><div class="basic-information"><label><span>全名 <em>*</em></span><input v-model="character.name" maxlength="40" placeholder="角色姓名"></label><label>年龄<input v-model="details.age" maxlength="20" placeholder="未设定"></label><label>性别<select v-model="details.gender"><option>未设定</option><option>男</option><option>女</option><option>不适用</option></select></label><label>身份 / 职业<input v-model="details.occupation" maxlength="80" placeholder="身份 / 职业"></label></div><label>一句话定位<textarea v-model="details.summary" rows="2" maxlength="120" placeholder="TA 是怎样的人，在故事里扮演怎样的角色？" /><small class="input-count">{{ details.summary.length }} / 120</small></label><label>详细设定<textarea v-model="details.backstory" class="backstory-input" rows="4" maxlength="1200" placeholder="记录性格、过去和动机，让角色的行动有据可循。" /><small class="input-count">{{ details.backstory.length }} / 1200</small></label></div>
        <aside class="relationship-card"><div class="mini-section-heading"><h2><Icon name="people" :size="16" />角色关系</h2><button @click="tab = 'relations'">查看 <Icon name="chevron" :size="12" /></button></div><div class="relationship-diagram"><div class="relation-node primary"><AssetTile :campus="draft.samplePreset === 'campus-club'" :index="index * 4" :label="character.name" portrait /><strong>{{ character.name || '主角' }}</strong><span>当前角色</span></div><span class="relation-line" aria-hidden="true" /><span class="relation-label">同场互动</span><div class="relation-node secondary"><AssetTile :campus="draft.samplePreset === 'campus-club'" :index="(index === 0 ? 1 : 0) * 4" :label="partner.name" portrait /><strong>{{ partner.name || '伙伴' }}</strong><span>共同出场 {{ sharedPanels }} 格</span></div></div><div class="relationship-note"><span class="orange-dot" />关系来自当前分镜的出场角色</div></aside>
      </div>
      <div v-else-if="tab === 'appearance'" class="appearance-form"><div class="section-heading"><h2>外观与造型</h2><span>保持这一篇的角色辨识度</span></div><label>外观设定<textarea v-model="character.appearance" rows="3" maxlength="500" /></label><label>辨识特征<input ref="traitsInput" v-model="character.traits" maxlength="300" placeholder="用顿号分隔，例如：圆眼镜、短黑发"></label><label>服装与配色<textarea v-model="character.costume" rows="3" maxlength="300" /></label><p class="quiet-note">这些是你的创作设定。下方预设样例图用于展示参考方式，不会随文字修改而变化。</p></div>
      <div v-else-if="tab === 'relations'" class="relations-detail"><h2>故事里，TA 与谁相遇？</h2><div class="relation-summary"><AssetTile :campus="draft.samplePreset === 'campus-club'" :index="index * 4" :label="character.name" portrait /><span>{{ character.name }} <Icon name="people" /></span><AssetTile :campus="draft.samplePreset === 'campus-club'" :index="(index === 0 ? 1 : 0) * 4" :label="partner.name" portrait /><span>{{ partner.name }}</span></div><p>两位角色在 <strong>{{ sharedPanels }}</strong> 格分镜中共同出现。</p><div class="related-panel-chips"><span v-for="(panel, panelIndex) in draft.panels" :key="panel.id" :class="{ together: panel.characterIds.includes(character.id) && panel.characterIds.includes(partner.id) }">{{ String(panelIndex + 1).padStart(2, '0') }}</span></div><label>人物关系与制作备注<textarea v-model="details.notes" rows="5" maxlength="1200" placeholder="例如：彼此陪伴，起初不善表达，结尾用一个动作回应。" /></label></div>
      <div v-else class="notes-form"><h2>给后续制作留下线索</h2><label>角色制作备注<textarea v-model="details.notes" rows="9" maxlength="1200" placeholder="写下表情、动作、道具或对白方面需要保持的细节。" /></label><p class="quiet-note">备注与角色一同保存到草稿，切换角色和刷新后可以继续编辑。</p></div>
      <LocalReferencePreview v-show="tab === 'appearance'" :character="character" :project-id="draft.id" :project-saved="projectSaved" :campus-lead="campusLead" />
      <section class="reference-gallery"><div class="mini-section-heading"><h2><Icon name="layers" :size="16" />造型与姿态参考 <span>预设样例</span></h2><span>{{ draft.samplePreset === 'campus-club' ? '头像 · 四分之三侧面 · 侧面 · 全身' : index === 0 ? '头像 · 侧面 · 背面 · 全身' : '头像 · 侧面 · 坐姿 · 动态' }}</span></div><div class="reference-tiles"><button v-for="n in 4" :key="n" :aria-label="`查看参考 ${n}`" @click="emit('reference', index * 4 + n - 1)"><AssetTile :campus="draft.samplePreset === 'campus-club'" :index="index * 4 + n - 1" :label="`角色样例参考 ${n}`" /><span>{{ (index === 0 ? ['头像', '侧面', '背面', '全身'] : ['头像', '侧面', '坐姿', '动态'])[n - 1] }}</span></button></div></section>
    </div>
    <footer class="character-editor-footer"><div><span class="spark-symbol">✦</span><strong>让角色走进故事</strong><small>设定确定后，到分镜里看看 TA 的每一个瞬间。</small></div><button class="wb-button primary" @click="emit('next')">查看分镜 <Icon name="arrow" :size="15" /></button></footer>
  </section>
</template>
