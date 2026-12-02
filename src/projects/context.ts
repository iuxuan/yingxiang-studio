import { inject, type InjectionKey } from 'vue';
import type { DeleteResourceReport } from './client.ts';

export interface ProjectAssetActions {
  deleteCharacterReferences: (characterId: string) => Promise<DeleteResourceReport | null>;
  deleteAnchor: (anchorId: string) => Promise<DeleteResourceReport | null>;
}

export const projectActionsKey: InjectionKey<ProjectAssetActions> = Symbol('project-asset-actions');

export function useProjectActions() {
  return inject(projectActionsKey, null);
}
