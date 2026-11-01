import { reactive } from 'vue';

export interface AuthUser { id: string; username: string }
interface SessionResponse { user: AuthUser | null; csrfToken: string }
export function createAuthClient(fetcher: typeof fetch = fetch) {
  const state = reactive({ user: null as AuthUser | null, ready: false, busy: false, error: '', available: false });
  let csrf = '';
  let refreshing: Promise<void> | null = null;
  async function request(path: string, credentials?: { username: string; password: string }): Promise<SessionResponse> {
    const response = await fetcher(`/api/auth/${path}`, {
      method: path === 'session' ? 'GET' : 'POST', credentials: 'same-origin', cache: 'no-store',
      headers: path === 'session' ? {} : { 'Content-Type': 'application/json', 'X-XSRF-TOKEN': csrf },
      body: path === 'session' ? undefined : JSON.stringify(credentials ?? {}), signal: AbortSignal.timeout(10000),
    });
    const body = await response.json().catch(() => null);
    if (!response.ok) throw new Error(body?.error || '登录服务暂不可用，请确认本地 Go 服务已启动。');
    if (!body || typeof body.csrfToken !== 'string' || (body.user !== null && (typeof body.user?.id !== 'string' || typeof body.user?.username !== 'string'))) throw new Error('登录服务响应不正确，请稍后重试。');
    return body;
  }
  function accept(session: SessionResponse) { state.user = session.user; csrf = session.csrfToken; state.available = true; }
  function refresh(): Promise<void> {
    if (refreshing) return refreshing;
    refreshing = (async () => {
      try { accept(await request('session')); state.error = ''; }
      catch { state.available = false; state.error = '登录服务尚未连接。请启动本地 Go 账号服务；访客仍可编辑和保存草稿。'; }
      finally { state.ready = true; refreshing = null; }
    })();
    return refreshing;
  }
  async function authenticate(action: 'login' | 'register' | 'logout', credentials?: { username: string; password: string }) {
    if (state.busy) return false;
    state.busy = true; state.error = '';
    try {
      if (refreshing) await refreshing;
      if (!csrf) { await refresh(); if (!csrf) throw new Error(state.error); }
      accept(await request(action, credentials));
      return true;
    } catch (error) {
      state.error = error instanceof Error ? error.message : '操作没有完成，请稍后再试。';
      return false;
    } finally { state.busy = false; }
  }
  return { state, refresh, authenticate };
}
export type AuthClient = ReturnType<typeof createAuthClient>;
