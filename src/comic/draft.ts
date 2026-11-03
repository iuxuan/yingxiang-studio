import fixture from '../../docs/examples/eight-panel-storyboard.json' with { type: 'json' };

export const STORAGE_KEY = 'yingxiang:comic-draft:v1';
export const styleOptions = [
  { id: 'CN_COLOR_CLEARLINE', name: '国漫 · 清线彩色', note: '清楚线稿，温暖日常', mark: '彩' },
  { id: 'KR_COLOR_WEBTOON', name: '韩漫 · 竖屏彩漫', note: '细腻情绪，滚动节奏', mark: '条' },
  { id: 'JP_MONO_TONE', name: '日漫 · 黑白页漫', note: '黑白对比，分格叙事', mark: '墨' },
] as const;
export const shotOptions = [
  { id: 'ESTABLISHING', name: '环境远景' }, { id: 'WIDE', name: '远景' },
  { id: 'MEDIUM', name: '中景' }, { id: 'CLOSE_UP', name: '近景' },
  { id: 'EXTREME_CLOSE_UP', name: '特写' },
] as const;
export type Step = 'characters' | 'story' | 'storyboard' | 'reader';
export type StylePreset = typeof styleOptions[number]['id'];
export interface CharacterDetails { age: string; gender: string; occupation: string; summary: string; backstory: string; notes: string }
export interface Character { id: string; name: string; appearance: string; costume: string; traits: string; details?: CharacterDetails }
export interface Dialogue { id: string; speakerId: string | null; kind: string; text: string }
export interface GeneratedImage { id: string; source: "mock" | "ark" }
export interface Panel {
  id: string; narrative: string; scene: string; shot: string; angle: string; action: string;
  emotion: string; characterIds: string[]; continuity: string; dialogues: Dialogue[]; sketchIndex: number; generatedImage?: GeneratedImage;
}
export interface ComicDraft {
  schemaVersion: 1; id: string; title: string; storyBrief: string; version: number; updatedAt: string;
  stylePreset: StylePreset; format: 'VERTICAL_STRIP' | 'PAGED';
  direction: 'TOP_TO_BOTTOM' | 'LEFT_TO_RIGHT' | 'RIGHT_TO_LEFT';
  characters: Character[]; panels: Panel[];
}
export interface DraftStorage { getItem(key: string): string | null; setItem(key: string, value: string): void }

// This separates browser draft spaces; it is not encryption or server-side authorization.
export function accountDraftStorage(storage: DraftStorage | null, accountId?: string): DraftStorage | null {
  if (!storage || !accountId) return storage;
  const scoped = (key: string) => `${key}:account:${accountId}`;
  return { getItem: key => storage.getItem(scoped(key)), setItem: (key, value) => storage.setItem(scoped(key), value) };
}

const template: ComicDraft = {
  schemaVersion: 1, id: fixture.project.id, title: fixture.project.title, storyBrief: fixture.project.storyBrief,
  version: 1, updatedAt: fixture.project.updatedAt, stylePreset: 'CN_COLOR_CLEARLINE',
  format: 'VERTICAL_STRIP', direction: 'TOP_TO_BOTTOM',
  characters: fixture.characters.map(({ profile, approvedVersion }) => ({
    id: profile.id, name: profile.name, appearance: approvedVersion.appearanceDescription,
    costume: approvedVersion.costumeDescription, traits: approvedVersion.distinctiveTraits.join('、'),
  })),
  panels: fixture.panels.map((panel, index) => ({
    id: panel.id, narrative: panel.narrativePurpose, scene: panel.sceneDescription, shot: panel.shotSize,
    angle: panel.cameraAngle, action: panel.primaryAction, emotion: panel.emotion,
    characterIds: panel.cast.map(member => member.characterId), continuity: panel.continuityNotes,
    dialogues: (fixture.dialoguesByPanel[panel.id as keyof typeof fixture.dialoguesByPanel] ?? []).map(dialogue => ({
      id: dialogue.id, speakerId: dialogue.speakerCharacterId, kind: dialogue.kind, text: dialogue.text,
    })), sketchIndex: index,
  })),
};

/** Adapt the documented fixture to a local prototype; never presents it as a model response. */
export function createSampleDraft(): ComicDraft {
  const ids = new Map<string, string>();
  const draft = JSON.parse(JSON.stringify(template), (_key, value: unknown) => {
    if (typeof value === 'string' && /^[0-9a-f-]{36}$/.test(value)) {
      if (!ids.has(value)) ids.set(value, crypto.randomUUID());
      return ids.get(value);
    }
    return value;
  }) as ComicDraft;
  draft.updatedAt = new Date().toISOString();
  return draft;
}

function matchesShape(value: unknown, example: unknown): boolean {
  if (example === null) return value === null || (typeof value === 'string' && value.length <= 100);
  if (typeof example === 'string') return typeof value === 'string' && value.length <= 6000;
  if (typeof example === 'number') return typeof value === 'number' && Number.isFinite(value);
  if (Array.isArray(example)) return Array.isArray(value) && value.length <= 32 && value.every(item => matchesShape(item, example[0]));
  if (typeof value !== 'object' || value === null || Array.isArray(value)) return false;
  return Object.entries(example as Record<string, unknown>).every(([key, item]) => matchesShape((value as Record<string, unknown>)[key], item));
}

export function isDraft(value: unknown): value is ComicDraft {
  if (!matchesShape(value, template)) return false;
  const draft = value as ComicDraft;
  if (draft.schemaVersion !== 1 || !Number.isSafeInteger(draft.version) || draft.version < 1 || !Number.isFinite(Date.parse(draft.updatedAt))) return false;
  if (!styleOptions.some(style => style.id === draft.stylePreset) || !['VERTICAL_STRIP', 'PAGED'].includes(draft.format)) return false;
  if (draft.format === 'VERTICAL_STRIP' ? draft.direction !== 'TOP_TO_BOTTOM' : !['LEFT_TO_RIGHT', 'RIGHT_TO_LEFT'].includes(draft.direction)) return false;
  if (draft.characters.length !== 2 || draft.panels.length !== 8) return false;
  const ids = [draft.id, ...draft.characters.map(c => c.id), ...draft.panels.flatMap(p => [p.id, ...p.dialogues.map(d => d.id)])];
  if (ids.some(id => !/^[0-9a-f-]{36}$/.test(id)) || new Set(ids).size !== ids.length) return false;
  const characterIds = new Set(draft.characters.map(c => c.id));
  return draft.title.length <= 80 && draft.storyBrief.length <= 1200 && draft.characters.every(c => c.name.length <= 40 && c.appearance.length <= 500 && c.costume.length <= 300 && c.traits.length <= 300
      && (c.details === undefined || (c.details !== null && typeof c.details === 'object'
        && Object.entries({ age: 20, gender: 20, occupation: 80, summary: 120, backstory: 1200, notes: 1200 }).every(([key, max]) => typeof c.details![key as keyof CharacterDetails] === 'string' && c.details![key as keyof CharacterDetails].length <= max))))
    && draft.panels.every(p => shotOptions.some(s => s.id === p.shot) && Number.isInteger(p.sketchIndex) && p.sketchIndex >= 0 && p.sketchIndex < 8
      && (p.generatedImage === undefined || (p.generatedImage !== null && typeof p.generatedImage.id === "string"
        && /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(p.generatedImage.id)
        && ["mock", "ark"].includes(p.generatedImage.source)))
      && p.characterIds.length > 0 && new Set(p.characterIds).size === p.characterIds.length && p.characterIds.every(id => characterIds.has(id))
      && [p.narrative, p.scene, p.angle, p.action, p.emotion, p.continuity].every(text => text.length <= 1000)
      && p.dialogues.length <= 8 && p.dialogues.every(d => ['NARRATION', 'SPEECH', 'SFX'].includes(d.kind) && d.text.length <= 500
        && (d.speakerId === null || p.characterIds.includes(d.speakerId))));
}

export function loadDraft(storage: DraftStorage | null) {
  let raw: string | null;
  try {
    if (!storage) throw new Error('Storage unavailable');
    raw = storage.getItem(STORAGE_KEY);
  } catch {
    return { draft: createSampleDraft(), raw: null, status: 'unavailable' as const };
  }
  if (raw === null) return { draft: createSampleDraft(), raw, status: 'empty' as const };
  try {
    if (raw.length > 150_000) throw new Error('Draft too large');
    const draft: unknown = JSON.parse(raw);
    if (!isDraft(draft)) return { draft: createSampleDraft(), raw, status: 'invalid' as const };
    return { draft, raw, status: 'loaded' as const };
  } catch {
    return { draft: createSampleDraft(), raw, status: 'invalid' as const };
  }
}

/** Compare the stored snapshot to avoid overwriting another tab's saved work. */
export function saveDraft(storage: DraftStorage | null, draft: ComicDraft, expectedRaw: string | null) {
  if (!isDraft(draft)) return { status: 'invalid' as const };
  try {
    if (!storage) throw new Error('Storage unavailable');
    if (storage.getItem(STORAGE_KEY) !== expectedRaw) return { status: 'conflict' as const };
    const next = { ...draft, version: draft.version + 1, updatedAt: new Date().toISOString() };
    const raw = JSON.stringify(next);
    storage.setItem(STORAGE_KEY, raw);
    return { status: 'saved' as const, raw, draft: next };
  } catch { return { status: 'unavailable' as const }; }
}

export function movePanel(draft: ComicDraft, id: string, offset: -1 | 1): boolean {
  const index = draft.panels.findIndex(panel => panel.id === id);
  const destination = index + offset;
  if (index < 0 || destination < 0 || destination >= draft.panels.length) return false;
  [draft.panels[index], draft.panels[destination]] = [draft.panels[destination]!, draft.panels[index]!];
  return true;
}

export function storyWarnings(draft: ComicDraft): string[] {
  const warnings: string[] = [];
  if (!draft.title.trim()) warnings.push('给作品起一个名字。');
  if (!draft.storyBrief.trim()) warnings.push('补充故事梗概，让分镜有共同的方向。');
  if (draft.characters.some(c => !c.name.trim() || !c.appearance.trim())) warnings.push('补充每位角色的姓名和外观。');
  draft.panels.forEach((p, index) => {
    if (!p.action.trim() || !p.narrative.trim() || !p.scene.trim()) warnings.push(`第 ${index + 1} 格还缺少动作、叙事目的或场景。`);
    if (p.dialogues.some(d => d.text.length > 80)) warnings.push(`第 ${index + 1} 格对白较长，建议缩短以方便阅读。`);
  });
  return warnings;
}
