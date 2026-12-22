import { validPageTemplates, type PageTemplateId } from './pageTemplates.ts';
import fixture from '../../docs/examples/eight-panel-storyboard.json' with { type: 'json' };

import { createCampusSampleDraft } from './campusSample.ts';

export const NO_SAMPLE_SKETCH = -1;
export const STORAGE_KEY = 'yingxiang:comic-draft:v1';
export const styleOptions = [
  { id: 'CN_COLOR_CLEARLINE', name: '国漫 · 清线彩色', note: '清楚线稿，温暖日常', mark: '彩' },
  { id: 'KR_COLOR_WEBTOON', name: '韩漫 · 细线彩色', note: '细线勾勒，清晰色块，靠眼神和姿态表现情绪', mark: '彩' },
  { id: 'JP_MONO_TONE', name: '日漫 · 黑白网点', note: '黑白对比，网点质感', mark: '墨' },
  { id: 'ANIME_3D', name: '3D · 半写实二次元', note: '立体五官、细致发丝、自然材质与光影', mark: '立' },
] as const;
export const shotOptions = [
  { id: 'ESTABLISHING', name: '环境远景' }, { id: 'WIDE', name: '远景' },
  { id: 'MEDIUM', name: '中景' }, { id: 'CLOSE_UP', name: '近景' },
  { id: 'EXTREME_CLOSE_UP', name: '特写' },
] as const;
export type Step = 'characters' | 'story' | 'storyboard' | 'reader';
export type StylePreset = typeof styleOptions[number]['id'];
export interface CharacterDetails { age: string; gender: string; occupation: string; summary: string; backstory: string; notes: string }
export interface CharacterLook { name: string; appearance: string; costume: string; traits: string }
export const referenceViews = [
  { id: 'FRONT', name: '正面', field: 'frontImageId' },
  { id: 'LEFT', name: '左侧面', field: 'leftImageId' },
  { id: 'BACK', name: '背面', field: 'backImageId' },
  { id: 'RIGHT', name: '右侧面', field: 'rightImageId' },
] as const;
export type ReferenceView = typeof referenceViews[number]['id'];
export interface CharacterVersion extends CharacterLook {
  id: string; imageId: string; turnaroundImageId?: string;
  frontImageId?: string; leftImageId?: string; backImageId?: string; rightImageId?: string;
}
export interface Character extends CharacterLook {
  id: string; details?: CharacterDetails; versions?: CharacterVersion[]; activeVersionId?: string;
}
export function characterReferenceURL(account: string, project: string, character: string, image: string) {
  return `/api/character-references/${account}/${project}/${character}/${image}`;
}
export interface ReferenceSelection { characterId: string; versionId: string; view?: ReferenceView; singleView?: boolean }
export function activeCharacterVersion(character: Character) {
  return character.versions?.find(version => version.id === character.activeVersionId);
}
export const MAX_DIALOGUES_PER_PANEL = 8;
export const dialogueKinds = [
  { id: 'SPEECH', name: '对白' },
  { id: 'NARRATION', name: '旁白' },
  { id: 'SFX', name: '音效' },
] as const;
export type DialogueKind = typeof dialogueKinds[number]['id'];
export const letteringPlacements = [
  { id: 'BELOW', name: '画外下方', note: '默认安全，不遮挡画面' },
  { id: 'ABOVE', name: '画外上方', note: '置于画面上方，不遮挡画面' },
  { id: 'OVERLAY_TOP', name: '画内顶部', note: '叠放画面顶部，过高或溢出自动退到画外下方' },
  { id: 'OVERLAY_BOTTOM', name: '画内底部', note: '叠放画面底部，过高或溢出自动退到画外下方' },
] as const;
export type LetteringPlacement = typeof letteringPlacements[number]['id'] | 'BALLOON';
export const DEFAULT_LETTERING_PLACEMENT: LetteringPlacement = 'BELOW';
export function panelLetteringPlacement(panel: Pick<Panel, 'letteringPlacement'>): LetteringPlacement {
  return panel.letteringPlacement ?? DEFAULT_LETTERING_PLACEMENT;
}
const shapes = ['ELLIPSE', 'BOX', 'SHOUT', 'INNER'] as const;
export type BalloonShape = typeof shapes[number];
export interface Balloon { x: number; y: number; tailX?: number; tailY?: number; shape?: BalloonShape }
export interface Crop { x: number; y: number; zoom: number }
export interface Dialogue { balloon?: Balloon; id: string; speakerId: string | null; kind: string; text: string }
export function dialogueLabel(dialogue: Pick<Dialogue, 'kind' | 'speakerId'>, characters: readonly Pick<Character, 'id' | 'name'>[]): string {
  const speaker = characters.find(person => person.id === dialogue.speakerId)?.name.trim();
  if (dialogue.kind === 'SFX') return speaker ? `音效 · ${speaker}` : '音效';
  if (dialogue.kind === 'NARRATION') return speaker ? `旁白 · ${speaker}` : '旁白';
  return speaker || '对白';
}
export function addDialogue(panel: Panel, defaults?: Partial<Pick<Dialogue, 'kind' | 'speakerId' | 'text'>>): Dialogue | null {
  if (panel.dialogues.length >= MAX_DIALOGUES_PER_PANEL) return null;
  const kind: DialogueKind = defaults?.kind === 'NARRATION' || defaults?.kind === 'SFX' || defaults?.kind === 'SPEECH'
    ? defaults.kind
    : (panel.characterIds.length ? 'SPEECH' : 'NARRATION');
  const requestedSpeaker = defaults?.speakerId !== undefined ? defaults.speakerId : (kind === 'SPEECH' ? panel.characterIds[0] ?? null : null);
  const speakerId = requestedSpeaker !== null && panel.characterIds.includes(requestedSpeaker) ? requestedSpeaker : null;
  const entry: Dialogue = { id: crypto.randomUUID(), speakerId, kind, text: defaults?.text ?? '' };
  panel.dialogues.push(entry);
  return entry;
}
export function removeDialogue(panel: Panel, id: string): boolean {
  const index = panel.dialogues.findIndex(line => line.id === id);
  if (index < 0) return false;
  panel.dialogues.splice(index, 1);
  return true;
}
export function moveDialogue(panel: Panel, id: string, offset: -1 | 1): boolean {
  const index = panel.dialogues.findIndex(line => line.id === id);
  const destination = index + offset;
  if (index < 0 || destination < 0 || destination >= panel.dialogues.length) return false;
  [panel.dialogues[index], panel.dialogues[destination]] = [panel.dialogues[destination]!, panel.dialogues[index]!];
  return true;
}
export interface GenerationAnchor { id: string; kind: 'SCENE' | 'PROP'; name: string; imageId: string; description: string }
export interface AnchorSelection { anchorId: string; visibility: 'VISIBLE' | 'OCCLUDED' }
export interface AnchorSnapshot extends GenerationAnchor { visibility: 'VISIBLE' | 'OCCLUDED' }
export function generationAnchorURL(account: string, project: string, image: string) {
  return `/api/generation-anchors/${account}/${project}/${image}`;
}
export interface GeneratedImage { id: string; source: 'mock' | 'ark' | 'upload'; references?: ReferenceSelection[]; anchors?: AnchorSnapshot[] }
export interface PanelOutfit { characterId: string; costume: string }
export interface Panel {
  crop?: Crop;
  id: string; narrative: string; scene: string; shot: string; angle: string; action: string;
  emotion: string; characterIds: string[]; continuity: string; dialogues: Dialogue[]; letteringPlacement?: LetteringPlacement; sketchIndex: number; generatedImage?: GeneratedImage; outfits?: PanelOutfit[]; referenceView?: ReferenceView; anchorReferences?: AnchorSelection[];
  previousImage?: GeneratedImage;
}
export function panelArtIndex(panel: Panel) {
  return panel.sketchIndex === NO_SAMPLE_SKETCH ? NO_SAMPLE_SKETCH : 8 + panel.sketchIndex;
}

export interface ComicDraft {
  pageTemplates?: PageTemplateId[];
  schemaVersion: 1; id: string; title: string; storyBrief: string; version: number; updatedAt: string;
  samplePreset?: 'campus-club' | 'campus-club-3d';
  stylePreset: StylePreset; format: 'VERTICAL_STRIP' | 'PAGED';
  direction: 'TOP_TO_BOTTOM' | 'LEFT_TO_RIGHT' | 'RIGHT_TO_LEFT';
  characters: Character[]; panels: Panel[]; anchors?: GenerationAnchor[];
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

export const isUUID = (value: unknown): value is string =>
  typeof value === 'string' && /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(value);

function validCharacterVersions(character: Character, ids: Set<string>) {
  const versions = character.versions;
  if (versions !== undefined) {
    if (!Array.isArray(versions) || versions.length > 12) return false;
    for (const version of versions) {
      if (!version || !isUUID(version.id) || ids.has(version.id) || !isUUID(version.imageId)
          || (version.turnaroundImageId !== undefined && !isUUID(version.turnaroundImageId))) return false;
      const views = referenceViews.map(view => version[view.field]);
      if (views.some(value => value !== undefined) && !views.every(isUUID)) return false;
      const fields = { name: 40, appearance: 500, costume: 300, traits: 300 } as const;
      if (!Object.entries(fields).every(([key, max]) => {
        const value = version[key as keyof CharacterLook];
        return typeof value === 'string' && value.length <= max && !value.includes('\0');
      })) return false;
      ids.add(version.id);
    }
  }
  return character.activeVersionId === undefined ||
    (isUUID(character.activeVersionId) && !!activeCharacterVersion(character));
}

export function validGenerationAnchor(anchor: GenerationAnchor) {
  return !!anchor && isUUID(anchor.id) && isUUID(anchor.imageId) && ['SCENE', 'PROP'].includes(anchor.kind)
    && typeof anchor.name === 'string' && !!anchor.name.trim() && anchor.name.length <= 60 && !anchor.name.includes('\0')
    && typeof anchor.description === 'string' && anchor.description.length <= 600 && !anchor.description.includes('\0');
}

function validAnchorSnapshots(snapshots: AnchorSnapshot[] | undefined) {
  return snapshots === undefined || Array.isArray(snapshots) && snapshots.length <= 3
    && snapshots.every(anchor => validGenerationAnchor(anchor) && ['VISIBLE', 'OCCLUDED'].includes(anchor.visibility)
      && (anchor.kind !== 'SCENE' || anchor.visibility === 'VISIBLE'))
    && new Set(snapshots.map(anchor => anchor.id)).size === snapshots.length
    && snapshots.filter(anchor => anchor.kind === 'SCENE').length <= 1;
}

function validGeneratedImage(asset: GeneratedImage | undefined, characters: Character[]) {
  if (asset === undefined) return true;
  if (!asset || !isUUID(asset.id) || !['mock', 'ark', 'upload'].includes(asset.source)) return false;
  if (!validAnchorSnapshots(asset.anchors)) return false;
  if (asset.references === undefined) return true;
  if (!Array.isArray(asset.references) || asset.references.length > 2) return false;
  const used = new Set<string>();
  return asset.references.every(reference => {
    if (!reference || used.has(reference.characterId)
        || (reference.view !== undefined && !referenceViews.some(view => view.id === reference.view))
        || (reference.singleView !== undefined && (typeof reference.singleView !== 'boolean' || reference.singleView && !reference.view))) return false;
    const character = characters.find(ch => ch.id === reference.characterId);
    if (!character?.versions?.some(version => version.id === reference.versionId)) return false;
    used.add(reference.characterId);
    return true;
  });
}

function inRange(n: number, min: number, max: number) {
  return Number.isFinite(n) && n >= min && n <= max;
}

function validBalloon(b?: Balloon) {
  return b === undefined || (!!b && Object.keys(b).every(k => ['x', 'y', 'tailX', 'tailY', 'shape'].includes(k))
    && inRange(b.x, -0.5, 1.5) && inRange(b.y, -0.5, 1.5)
    && (b.shape === undefined || shapes.includes(b.shape))
    && (b.tailX === undefined ? b.tailY === undefined
      : b.tailY !== undefined && inRange(b.tailX, -0.5, 1.5) && inRange(b.tailY, -0.5, 1.5)));
}

function validCrop(c?: Crop) {
  return c === undefined || (!!c && Object.keys(c).every(k => ['x', 'y', 'zoom'].includes(k))
    && inRange(c.x, 0, 1) && inRange(c.y, 0, 1) && inRange(c.zoom, 1, 4));
}

export function isDraft(value: unknown): value is ComicDraft {
  if (!matchesShape(value, template)) return false;
  const draft = value as ComicDraft;
  if (draft.pageTemplates !== undefined && !validPageTemplates(draft.pageTemplates)) return false;
  if (draft.schemaVersion !== 1 || !Number.isSafeInteger(draft.version) || draft.version < 1 || !Number.isFinite(Date.parse(draft.updatedAt))) return false;
  if (draft.samplePreset !== undefined && !['campus-club', 'campus-club-3d'].includes(draft.samplePreset)) return false;
  if (!styleOptions.some(style => style.id === draft.stylePreset) || !['VERTICAL_STRIP', 'PAGED'].includes(draft.format)) return false;
  if (draft.format === 'VERTICAL_STRIP' ? draft.direction !== 'TOP_TO_BOTTOM' : !['LEFT_TO_RIGHT', 'RIGHT_TO_LEFT'].includes(draft.direction)) return false;
  if (draft.characters.length !== 2 || draft.panels.length !== 8) return false;
  const ids = [draft.id, ...draft.characters.map(c => c.id), ...draft.panels.flatMap(p => [p.id, ...p.dialogues.map(d => d.id)])];
  if (ids.some(id => !/^[0-9a-f-]{36}$/.test(id)) || new Set(ids).size !== ids.length) return false;
  const usedIds = new Set(ids);
  if (!draft.characters.every(character => validCharacterVersions(character, usedIds))) return false;
  if (draft.anchors !== undefined) {
    if (!Array.isArray(draft.anchors) || draft.anchors.length > 12) return false;
    for (const anchor of draft.anchors) {
      if (!validGenerationAnchor(anchor) || usedIds.has(anchor.id)) return false;
      usedIds.add(anchor.id);
    }
  }
  const characterIds = new Set(draft.characters.map(c => c.id));
  return draft.title.length <= 80 && draft.storyBrief.length <= 1200 && draft.characters.every(c => c.name.length <= 40 && c.appearance.length <= 500 && c.costume.length <= 300 && c.traits.length <= 300
      && (c.details === undefined || (c.details !== null && typeof c.details === 'object'
        && Object.entries({ age: 20, gender: 20, occupation: 80, summary: 120, backstory: 1200, notes: 1200 }).every(([key, max]) => typeof c.details![key as keyof CharacterDetails] === 'string' && c.details![key as keyof CharacterDetails].length <= max))))
    && draft.panels.every(p => shotOptions.some(s => s.id === p.shot) && Number.isInteger(p.sketchIndex) && p.sketchIndex >= NO_SAMPLE_SKETCH && p.sketchIndex < 8
      && validCrop(p.crop)
      && (p.letteringPlacement === undefined || p.letteringPlacement === 'BALLOON' || letteringPlacements.some(item => item.id === p.letteringPlacement))
      && (p.referenceView === undefined || referenceViews.some(view => view.id === p.referenceView))
      && validGeneratedImage(p.generatedImage, draft.characters)
      && (p.previousImage === undefined || (!!p.generatedImage && validGeneratedImage(p.previousImage, draft.characters)
        && p.previousImage.id !== p.generatedImage.id))
      && (p.anchorReferences === undefined || (Array.isArray(p.anchorReferences) && p.anchorReferences.length <= 3
        && p.anchorReferences.every(selection => {
          const anchor = draft.anchors?.find(anchor => anchor.id === selection?.anchorId);
          return anchor && ['VISIBLE', 'OCCLUDED'].includes(selection.visibility) && (anchor.kind !== 'SCENE' || selection.visibility === 'VISIBLE');
        }) && new Set(p.anchorReferences.map(selection => selection.anchorId)).size === p.anchorReferences.length
        && p.anchorReferences.filter(selection => draft.anchors?.find(anchor => anchor.id === selection.anchorId)?.kind === 'SCENE').length <= 1))
      && (p.outfits === undefined || (Array.isArray(p.outfits) && p.outfits.length <= draft.characters.length
        && p.outfits.every(outfit => outfit && characterIds.has(outfit.characterId)
          && typeof outfit.costume === 'string' && outfit.costume.length <= 300 && !outfit.costume.includes('\0'))
        && new Set(p.outfits.map(outfit => outfit.characterId)).size === p.outfits.length))
      && p.characterIds.length > 0 && new Set(p.characterIds).size === p.characterIds.length && p.characterIds.every(id => characterIds.has(id))
      && [p.narrative, p.scene, p.angle, p.action, p.emotion, p.continuity].every(text => text.length <= 1000)
      && p.dialogues.length <= 8 && p.dialogues.every(d => validBalloon(d.balloon) && ['NARRATION', 'SPEECH', 'SFX'].includes(d.kind) && d.text.length <= 500
        && (d.speakerId === null || p.characterIds.includes(d.speakerId))));
}

export function loadDraft(storage: DraftStorage | null) {
  let raw: string | null;
  try {
    if (!storage) throw new Error('Storage unavailable');
    raw = storage.getItem(STORAGE_KEY);
  } catch {
    return { draft: createCampusSampleDraft(), raw: null, status: 'unavailable' as const };
  }
  if (raw === null) return { draft: createCampusSampleDraft(), raw, status: 'empty' as const };
  try {
    if (raw.length > 150_000) throw new Error('Draft too large');
    const draft: unknown = JSON.parse(raw);
    if (!isDraft(draft)) return { draft: createCampusSampleDraft(), raw, status: 'invalid' as const };
    return { draft, raw, status: 'loaded' as const };
  } catch {
    return { draft: createCampusSampleDraft(), raw, status: 'invalid' as const };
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
