import { isDraft, type ComicDraft } from '../comic/draft.ts';
import type { AuthClient } from '../auth/client.ts';
export interface ProjectSummary { id: string; title: string; version: number; updatedAt: string }
export interface ProjectPage { projects: ProjectSummary[]; nextCursor: string }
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
  };
}
export type ProjectClient = ReturnType<typeof createProjectClient>;
