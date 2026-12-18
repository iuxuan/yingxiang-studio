import type { ComicDraft, Step, StylePreset } from '../comic/draft.ts';
import { applyReadingPreset, type ReadingPreset } from '../comic/reading.ts';

export interface StudioLaunchSeed {
  storyBrief?: string;
  stylePreset?: StylePreset;
  readingPreset?: ReadingPreset;
  step?: Step;
}

const VALID_STEPS: readonly Step[] = ['story', 'characters', 'storyboard', 'reader'];

let pendingSeed: StudioLaunchSeed | null = null;

export function isStudioHash(hash: string): boolean {
  const normalized = (hash || '').trim().toLowerCase();
  return normalized === '#dashboard'
    || normalized === '#comic'
    || normalized.startsWith('#comic/');
}

export function studioStepFromHash(hash: string, fallback: Step = 'characters'): Step {
  const normalized = (hash || '').trim();
  for (const step of VALID_STEPS) {
    if (normalized === `#comic/${step}`) return step;
  }
  return fallback;
}

export function setStudioLaunchSeed(seed: StudioLaunchSeed | null): void {
  pendingSeed = seed ? { ...seed } : null;
}

export function consumeStudioLaunchSeed(): StudioLaunchSeed | null {
  const seed = pendingSeed;
  pendingSeed = null;
  return seed;
}

export function applyStudioLaunchSeed(draft: ComicDraft, seed: StudioLaunchSeed): boolean {
  let changed = false;
  if (typeof seed.storyBrief === 'string' && seed.storyBrief.trim()) {
    draft.storyBrief = seed.storyBrief.trim();
    changed = true;
  }
  if (seed.stylePreset) {
    draft.stylePreset = seed.stylePreset;
    changed = true;
  }
  if (seed.readingPreset) {
    applyReadingPreset(draft, seed.readingPreset);
    changed = true;
  }
  return changed;
}
