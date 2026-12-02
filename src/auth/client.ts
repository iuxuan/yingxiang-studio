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
    if (!response.ok) throw Object.assign(new Error(body?.error || '登录服务暂不可用，请确认本地 Go 服务已启动。'), { status: response.status });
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
      let result: SessionResponse;
      try { result = await request(action, credentials); }
      catch (error) {
        if (action === 'logout' || !(error instanceof Error) || !('status' in error) || !(error.status === 403 || error.status === 401 && error.message.includes('会话'))) throw error;
        // Explicit login submission may recover an expired/rotated session without
        // remounting the editor and dropping unsaved work before authentication succeeds.
        csrf = (await request('session')).csrfToken;
        result = await request(action, credentials);
      }
      accept(result);
      return true;
    } catch (error) {
      state.error = error instanceof Error ? error.message : '操作没有完成，请稍后再试。';
      return false;
    } finally { state.busy = false; }
  }
  async function api(path: string, method: string, body: unknown, accountID: string, extra: Record<string, string> = {}, timeoutMs = 10000) {
    if (state.user?.id !== accountID || state.busy) throw new Error('账号状态已变化，请先完成登录操作。');
    const multipart = body instanceof FormData;
    let response: Response;
    try { response = await fetcher(path, {
      method, credentials: 'same-origin', cache: 'no-store', signal: AbortSignal.timeout(timeoutMs),
      headers: { ...(multipart ? {} : { 'Content-Type': 'application/json' }), 'X-XSRF-TOKEN': csrf, 'X-Account-ID': accountID, ...extra },
      body: multipart ? body : body === undefined ? undefined : JSON.stringify(body),
    }); } catch { throw new Error('项目服务连接失败，当前修改仍保留。请确认本地服务已启动后重试。'); }
    const value = await response.json().catch(() => null);
    if (state.user?.id !== accountID) throw new Error('账号已切换，旧请求结果未应用。');
    if (!response.ok) throw Object.assign(new Error(value?.error || '项目服务暂不可用，当前修改仍保留。'), { status: response.status });
    return value;
  }
  async function download(path: string, accountID: string, timeoutMs = 45000): Promise<{ blob: Blob; filename: string }> {
    if (state.user?.id !== accountID || state.busy) throw new Error('账号状态已变化，请先完成登录操作。');
    let response: Response;
    try {
      response = await fetcher(path, {
        method: 'GET', credentials: 'same-origin', cache: 'no-store', signal: AbortSignal.timeout(timeoutMs),
        headers: { 'X-Account-ID': accountID },
      });
    } catch {
      throw new Error('备份服务连接失败，请确认本地服务已启动后重试。');
    }
    if (state.user?.id !== accountID) throw new Error('账号已切换，旧下载结果未应用。');
    if (!response.ok) {
      const value = await response.json().catch(() => null);
      throw Object.assign(new Error(value?.error || '备份导出失败，请稍后重试。'), { status: response.status });
    }
    const disposition = response.headers.get('Content-Disposition') ?? '';
    const match = disposition.match(/filename="([^"]+)"/i);
    const filename = match?.[1] || 'yingxiang-backup.zip';
    return { blob: await response.blob(), filename };
  }
  return { state, refresh, authenticate, api, download };
}
export type AuthClient = ReturnType<typeof createAuthClient>;
