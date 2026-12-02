import { reactive } from 'vue';
import type { ComicDraft } from '../comic/draft.ts';
import type { ProjectClient, ProjectSummary } from './client.ts';

// Request state is independent of components, making delayed responses and retries testable.
export function createProjectState(client: ProjectClient) {
  const state = reactive({ busy: false, error: '', initialized: false, projects: [] as ProjectSummary[], nextCursor: '', version: 0, id: '', conflict: false });
  let disposed = false;
  let pendingCreate: ComicDraft | null = null;
  function dispose() { disposed = true; }
  function upsertSummary(saved: ComicDraft) {
    const item = { id: saved.id, title: saved.title, version: saved.version, updatedAt: saved.updatedAt };
    state.projects = [item, ...state.projects.filter(p => p.id !== saved.id)];
  }
  async function list(more = false) {
    const page = await client.list(more ? state.nextCursor : '');
    if (disposed) return;
    state.projects = more ? [...state.projects, ...page.projects.filter(p => !state.projects.some(x => x.id === p.id))] : page.projects;
    state.nextCursor = page.nextCursor;
  }
  async function run<T>(work: () => Promise<T>): Promise<T | null> {
    if (state.busy || disposed) return null;
    state.busy = true; state.error = '';
    try { const result = await work(); return disposed ? null : result; }
    catch (error) { if (!disposed) state.error = error instanceof Error ? error.message : '项目操作失败，请重试。'; return null; }
    finally { if (!disposed) state.busy = false; }
  }
  async function refresh(more = false) { return run(async () => { await list(more); return true; }); }
  async function load(id: string) {
    return run(async () => {
      const draft = await client.load(id);
      if (!disposed) { state.id = draft.id; state.version = draft.version; state.conflict = false; pendingCreate = null; }
      return draft;
    });
  }
  async function save(draft: ComicDraft) {
    return run(async () => {
      const creating = !state.id;
      // A timed-out POST may already have committed. Retry its exact original payload/key.
      const snapshot = creating ? pendingCreate ?? structuredClone(draft) : { ...structuredClone(draft), version: state.version };
      if (creating) pendingCreate = snapshot;
      try {
        const saved = await client.save(snapshot, creating);
        if (!disposed) {
          state.id = saved.id; state.version = saved.version; state.conflict = false; pendingCreate = null;
          upsertSummary(saved);
        }
        return { saved, snapshot };
      } catch (error) {
        if (creating && error instanceof Error && 'status' in error && Number(error.status) >= 400 && Number(error.status) < 500 && error.status !== 409) pendingCreate = null;
        if (!disposed) state.conflict = error instanceof Error && error.message.includes('版本');
        throw error;
      }
    });
  }
  async function exportBackup(id: string) {
    return run(async () => client.exportBackup(id));
  }
  async function importBackup(file: File) {
    return run(async () => {
      const result = await client.importBackup(file);
      if (!disposed) {
        state.id = result.project.id;
        state.version = result.project.version;
        state.conflict = false;
        pendingCreate = null;
        upsertSummary(result.project);
      }
      return result;
    });
  }
  async function removeProject(id: string) {
    return run(async () => {
      const report = await client.deleteProject(id);
      if (!disposed) {
        state.projects = state.projects.filter(item => item.id !== id);
        if (state.id === id) {
          state.id = '';
          state.version = 0;
          state.conflict = false;
          pendingCreate = null;
        }
      }
      return report;
    });
  }
  async function deleteCharacterReferences(projectId: string, characterId: string) {
    return run(async () => {
      const report = await client.deleteCharacterReferences(projectId, characterId);
      if (!disposed && state.id === report.project.id) {
        state.version = report.project.version;
        state.conflict = false;
        upsertSummary(report.project);
      }
      return report;
    });
  }
  async function deleteAnchor(projectId: string, anchorId: string) {
    return run(async () => {
      const report = await client.deleteAnchor(projectId, anchorId);
      if (!disposed && state.id === report.project.id) {
        state.version = report.project.version;
        state.conflict = false;
        upsertSummary(report.project);
      }
      return report;
    });
  }
  function reset() { state.id = ''; state.version = 0; state.conflict = false; state.error = ''; pendingCreate = null; }
  return {
    state, refresh, load, save, exportBackup, importBackup, removeProject,
    deleteCharacterReferences, deleteAnchor, reset, dispose,
  };
}
