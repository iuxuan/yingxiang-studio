import { isDraft, type ComicDraft } from '../comic/draft.ts';
import type { AuthClient } from '../auth/client.ts';

export interface ProjectSummary { id: string; title: string; version: number; updatedAt: string }
export interface ProjectPage { projects: ProjectSummary[]; nextCursor: string }
export interface BackupImportResult {
  project: ComicDraft;
  importedAssets: number;
  sourceProjectId: string;
  sourceVersion: number;
}
export interface DeleteProjectReport {
  deleted: boolean;
  projectId: string;
  removedReferenceFiles: number;
  removedPanelImages: number;
  note: string;
}
export interface DeleteResourceReport {
  project: ComicDraft;
  removedFiles: number;
  note: string;
}

export function createProjectClient(auth: AuthClient) {
  const accountID = auth.state.user!.id;
  return {
    async list(cursor = ''): Promise<ProjectPage> {
      return auth.api(`/api/projects${cursor ? `?cursor=${encodeURIComponent(cursor)}` : ''}`, 'GET', undefined, accountID);
    },
    async load(id: string): Promise<ComicDraft> {
      const value = await auth.api(`/api/projects/${encodeURIComponent(id)}`, 'GET', undefined, accountID);
      if (!isDraft(value)) throw new Error('项目数据无法识别，当前内容未替换。');
      return value;
    },
    async save(draft: ComicDraft, create: boolean): Promise<ComicDraft> {
      const value = await auth.api(create ? '/api/projects' : `/api/projects/${draft.id}/draft`, create ? 'POST' : 'PUT', draft, accountID, create ? { 'Idempotency-Key': draft.id } : {});
      if (!isDraft(value) || value.id !== draft.id) throw new Error('保存响应无法识别，请重新读取确认。');
      return value;
    },
    async exportBackup(id: string): Promise<{ blob: Blob; filename: string }> {
      return auth.download(`/api/projects/${encodeURIComponent(id)}/backup`, accountID, 45000);
    },
    async importBackup(file: File): Promise<BackupImportResult> {
      const form = new FormData();
      form.set('archive', file);
      const value = await auth.api('/api/projects/import', 'POST', form, accountID, {}, 45000);
      if (!value || !isDraft(value.project)) throw new Error('备份导入响应无法识别，请刷新项目列表确认。');
      return {
        project: value.project,
        importedAssets: typeof value.importedAssets === 'number' ? value.importedAssets : 0,
        sourceProjectId: typeof value.sourceProjectId === 'string' ? value.sourceProjectId : '',
        sourceVersion: typeof value.sourceVersion === 'number' ? value.sourceVersion : 1,
      };
    },
    async deleteProject(id: string): Promise<DeleteProjectReport> {
      const value = await auth.api(`/api/projects/${encodeURIComponent(id)}`, 'DELETE', {}, accountID, {}, 15000);
      if (!value?.deleted) throw new Error('删除响应无法识别，请刷新项目列表确认。');
      return value as DeleteProjectReport;
    },
    async deleteCharacterReferences(projectId: string, characterId: string): Promise<DeleteResourceReport> {
      const value = await auth.api(
        `/api/projects/${encodeURIComponent(projectId)}/characters/${encodeURIComponent(characterId)}/references`,
        'DELETE',
        {},
        accountID,
        {},
        15000,
      );
      if (!value || !isDraft(value.project)) throw new Error('参考照删除响应无法识别，请重新读取确认。');
      return value as DeleteResourceReport;
    },
    async deleteAnchor(projectId: string, anchorId: string): Promise<DeleteResourceReport> {
      const value = await auth.api(
        `/api/projects/${encodeURIComponent(projectId)}/anchors/${encodeURIComponent(anchorId)}`,
        'DELETE',
        {},
        accountID,
        {},
        15000,
      );
      if (!value || !isDraft(value.project)) throw new Error('参考删除响应无法识别，请重新读取确认。');
      return value as DeleteResourceReport;
    },
  };
}
export type ProjectClient = ReturnType<typeof createProjectClient>;
