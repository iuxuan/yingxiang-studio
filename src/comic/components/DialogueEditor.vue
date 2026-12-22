<script setup lang="ts">
import { computed, nextTick, ref, useId } from 'vue';
import {
  addDialogue,
  dialogueKinds,
  letteringPlacements,
  MAX_DIALOGUES_PER_PANEL,
  moveDialogue,
  panelLetteringPlacement,
  removeDialogue,
  type ComicDraft,
  type Dialogue,
  type DialogueKind,
  type LetteringPlacement,
  type Panel,
} from '../draft.ts';
import { usesCells, useBalloons } from '../lettering.ts';
import Icon from './WorkbenchIcon.vue';

const props = defineProps<{ draft: ComicDraft; panel: Panel }>();
const options = [{ id: 'BALLOON', name: '画内气泡' }, ...letteringPlacements] as const;
const uid = useId();
const addButton = ref<HTMLButtonElement | null>(null);
const rowContainer = ref<HTMLElement | null>(null);

const castCharacters = computed(() =>
  props.draft.characters.filter(character => props.panel.characterIds.includes(character.id)),
);
const activePlacement = computed(() => panelLetteringPlacement(props.panel));
const canAdd = computed(() => props.panel.dialogues.length < MAX_DIALOGUES_PER_PANEL);

function choosePlacement(placement: LetteringPlacement) {
  props.panel.letteringPlacement = placement;
}

async function handleAdd() {
  const created = addDialogue(props.panel);
  if (!created) return;
  await nextTick();
  const field = rowContainer.value?.querySelector<HTMLTextAreaElement>(`#${CSS.escape(`${uid}-text-${created.id}`)}`);
  field?.focus();
}

async function handleRemove(id: string, index: number) {
  if (!removeDialogue(props.panel, id)) return;
  await nextTick();
  const remaining = rowContainer.value?.querySelectorAll<HTMLButtonElement>('[data-dialogue-delete]');
  if (remaining && remaining.length > 0) {
    const target = remaining[Math.min(index, remaining.length - 1)];
    target?.focus();
  } else {
    addButton.value?.focus();
  }
}

function handleMove(id: string, offset: -1 | 1) {
  moveDialogue(props.panel, id, offset);
}

function handleKindChange(dialogue: Dialogue, event: Event) {
  const nextKind = (event.target as HTMLSelectElement).value as DialogueKind;
  dialogue.kind = nextKind;
  if (nextKind === 'NARRATION' || nextKind === 'SFX') {
    dialogue.speakerId = null;
  } else if (nextKind === 'SPEECH' && dialogue.speakerId === null && props.panel.characterIds.length > 0) {
    dialogue.speakerId = props.panel.characterIds[0]!;
  }
}

function handleSpeakerChange(dialogue: Dialogue, event: Event) {
  const raw = (event.target as HTMLSelectElement).value;
  dialogue.speakerId = raw ? raw : null;
}

function unassignedSpeakerLabel(kind: string) {
  if (kind === 'SFX') return '无说话人（音效）';
  if (kind === 'NARRATION') return '无说话人（旁白）';
  return '未指定说话人';
}
</script>

<template>
  <div ref="rowContainer" class="script-dialogues full-field">
    <div class="section-heading dialogue-toolbar">
      <h2><Icon name="note" :size="16" />对白与文字</h2>
      <div class="dialogue-toolbar-actions">
        <span class="dialogue-count">{{ panel.dialogues.length }} / {{ MAX_DIALOGUES_PER_PANEL }} 条</span>
        <button
          ref="addButton"
          type="button"
          class="wb-button dialogue-add-button"
          :disabled="!canAdd"
          aria-label="新增对白"
          @click="handleAdd"
        >
          <Icon name="plus" :size="14" />新增对白
        </button>
      </div>
    </div>

    <fieldset class="lettering-placement-group">
      <legend>本格文字位置</legend>
      <p v-if="usesCells(draft)">分格页的文字固定使用画内气泡</p>
      <div v-else class="lettering-placement-options">
        <label
          v-for="option in options"
          :key="option.id"
          :for="`${uid}-placement-${option.id}`"
          class="placement-option"
          :class="{ selected: activePlacement === option.id }"
        >
          <input
            :id="`${uid}-placement-${option.id}`"
            type="radio"
            :name="`${uid}-lettering-placement`"
            :value="option.id"
            :checked="activePlacement === option.id"
            @change="choosePlacement(option.id)"
          >
          <span>{{ option.name }}</span>
        </label>
      </div>
      <button v-if="draft.panels.some(p => p.letteringPlacement !== 'BALLOON')" type="button"
        class="wb-button" @click="useBalloons(draft)">整篇改用画内气泡</button>
    </fieldset>

    <p v-if="!panel.dialogues.length" class="dialogue-empty">
      本格暂无对白。点击「新增对白」可添加对白、旁白或音效。
    </p>

    <div
      v-for="(dialogue, idx) in panel.dialogues"
      :key="dialogue.id"
      class="script-dialogue-card"
      :data-dialogue-id="dialogue.id"
    >
      <div class="dialogue-card-header">
        <span class="dialogue-index">第 {{ idx + 1 }} 条</span>
        <div class="dialogue-row-actions">
          <button
            type="button"
            class="dialogue-action-button"
            :disabled="idx === 0"
            :aria-label="`上移第 ${idx + 1} 条对白`"
            @click="handleMove(dialogue.id, -1)"
          >
            上移
          </button>
          <button
            type="button"
            class="dialogue-action-button"
            :disabled="idx === panel.dialogues.length - 1"
            :aria-label="`下移第 ${idx + 1} 条对白`"
            @click="handleMove(dialogue.id, 1)"
          >
            下移
          </button>
          <button
            type="button"
            class="dialogue-action-button danger"
            data-dialogue-delete
            :aria-label="`删除第 ${idx + 1} 条对白`"
            @click="handleRemove(dialogue.id, idx)"
          >
            删除
          </button>
        </div>
      </div>

      <div class="script-dialogue-meta">
        <div class="dialogue-field">
          <label :for="`${uid}-kind-${dialogue.id}`">类型</label>
          <select
            :id="`${uid}-kind-${dialogue.id}`"
            :value="dialogue.kind"
            @change="handleKindChange(dialogue, $event)"
          >
            <option v-for="kind in dialogueKinds" :key="kind.id" :value="kind.id">
              {{ kind.name }}
            </option>
          </select>
        </div>

        <div class="dialogue-field">
          <label :for="`${uid}-speaker-${dialogue.id}`">说话人</label>
          <select
            :id="`${uid}-speaker-${dialogue.id}`"
            :value="dialogue.speakerId ?? ''"
            @change="handleSpeakerChange(dialogue, $event)"
          >
            <option value="">{{ unassignedSpeakerLabel(dialogue.kind) }}</option>
            <option v-for="character in castCharacters" :key="character.id" :value="character.id">
              {{ character.name || '未命名角色' }}
            </option>
          </select>
        </div>
      </div>

      <div class="dialogue-field">
        <div class="dialogue-text-label">
          <label :for="`${uid}-text-${dialogue.id}`">文字内容</label>
          <span class="dialogue-char-count">{{ dialogue.text.length }} / 500</span>
        </div>
        <textarea
          :id="`${uid}-text-${dialogue.id}`"
          v-model="dialogue.text"
          rows="2"
          maxlength="500"
        />
        <p v-if="!dialogue.text.trim()" class="dialogue-blank-note">
          空白条编辑时保留，阅读预览中不会显示空气泡。
        </p>
      </div>
    </div>
  </div>
</template>
