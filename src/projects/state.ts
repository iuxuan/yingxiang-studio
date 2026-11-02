import { reactive } from 'vue';
import type { ComicDraft } from '../comic/draft.ts';
import type { ProjectClient, ProjectSummary } from './client.ts';

// Request state is independent of components, making delayed responses and retries testable.
export function createProjectState(client: ProjectClient) {
  const state = reactive({ busy: false, error: '', initialized: false, projects: [] as ProjectSummary[], nextCursor: '', version: 0, id: '', conflict: false });
  let disposed = false;
  let pendingCreate: ComicDraft | null = null;
  function dispose() { disposed = true; }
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
          const item = { id: saved.id, title: saved.title, version: saved.version, updatedAt: saved.updatedAt };
          state.projects = [item, ...state.projects.filter(p => p.id !== saved.id)];
        }
        return { saved, snapshot };
      } catch (error) {
        if (creating && error instanceof Error && 'status' in error && Number(error.status) >= 400 && Number(error.status) < 500 && error.status !== 409) pendingCreate = null;
        if (!disposed) state.conflict = error instanceof Error && error.message.includes('版本');
        throw error;
      }
    });
  }
  function reset() { state.id = ''; state.version = 0; state.conflict = false; state.error = ''; pendingCreate = null; }
  return { state, refresh, load, save, reset, dispose };
}
