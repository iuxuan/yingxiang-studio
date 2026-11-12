import test from 'node:test';
import assert from 'node:assert/strict';
import { createAuthClient } from '../src/auth/client.ts';
import { accountDraftStorage, createSampleDraft, loadDraft, saveDraft } from '../src/comic/draft.ts';

const guest = { user: null, csrfToken: 'guest-csrf' };
const signedIn = { user: { id: 'account-a', username: 'artist_a' }, csrfToken: 'signed-in-csrf' };
const response = (body, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

test('真实服务成功响应后才更新登录状态，失败不会伪造登录', async () => {
  let fail = true;
  const auth = createAuthClient(async (url, options) => {
    if (url.endsWith('/session')) return response(guest);
    assert.equal(options.credentials, 'same-origin');
    assert.equal(options.headers['X-XSRF-TOKEN'], guest.csrfToken);
    assert.equal(options.method, 'POST');
    return fail ? response({ error: '账号或密码不正确。' }, 401) : response(signedIn);
  });
  await auth.refresh();
  assert.equal(await auth.authenticate('login', { username: 'artist_a', password: 'incorrect-password' }), false);
  assert.equal(auth.state.user, null);
  fail = false;
  assert.equal(await auth.authenticate('login', { username: 'artist_a', password: 'correct-password' }), true);
  assert.equal(auth.state.user.username, 'artist_a');
});

test('退出失败保留账号，退出成功后清除账号并使用轮换后的 CSRF', async () => {
  let fail = true;
  const auth = createAuthClient(async (url, options) => {
    if (url.endsWith('/session')) return response(signedIn);
    assert.equal(options.headers['X-XSRF-TOKEN'], signedIn.csrfToken);
    return fail ? response({ error: '服务暂不可用' }, 503) : response(guest);
  });
  await auth.refresh();
  assert.equal(await auth.authenticate('logout'), false);
  assert.equal(auth.state.user.id, 'account-a');
  fail = false;
  assert.equal(await auth.authenticate('logout'), true);
  assert.equal(auth.state.user, null);
});

test('服务未启动时访客可进入编辑，登录不能被模拟为成功', async () => {
  const auth = createAuthClient(async () => { throw new Error('connection refused'); });
  await auth.refresh();
  assert.equal(auth.state.ready, true);
  assert.equal(auth.state.available, false);
  assert.equal(auth.state.user, null);
  assert.equal(await auth.authenticate('register', { username: 'artist_a', password: 'correct-password' }), false);
});

test('候选图上传保留表单内容与会话检查所需的请求头', async () => {
  const auth = createAuthClient(async (url, options) => {
    if (url.endsWith('/session')) return response(signedIn);
    const request = new Request(`http://127.0.0.1${url}`, options);
    assert.match(request.headers.get('content-type'), /^multipart\/form-data; boundary=/);
    assert.equal(request.headers.get('x-account-id'), signedIn.user.id);
    assert.equal(request.headers.get('x-xsrf-token'), signedIn.csrfToken);
    const body = await request.formData();
    assert.equal(body.get('panelId'), 'panel-a');
    assert.equal(body.get('image').name, 'candidate.png');
    assert.equal(await body.get('image').text(), 'image bytes');
    return response({ source: 'upload' }, 201);
  });
  await auth.refresh();
  const form = new FormData();
  form.set('panelId', 'panel-a');
  form.set('image', new Blob(['image bytes'], { type: 'image/png' }), 'candidate.png');
  assert.deepEqual(await auth.api('/api/panel-images/upload', 'POST', form, signedIn.user.id), { source: 'upload' });
});

test('进行中的会话刷新不会迟到覆盖刚完成的登录', async () => {
  let resolveSession, sessionCalls = 0;
  const pending = new Promise(resolve => { resolveSession = resolve; });
  const auth = createAuthClient(async url => {
    if (url.endsWith('/session')) { sessionCalls++; await pending; return response(guest); }
    return response(signedIn);
  });
  const first = auth.refresh(), second = auth.refresh();
  const login = auth.authenticate('login', { username: 'artist_a', password: 'correct-password' });
  resolveSession();
  await Promise.all([first, second, login]);
  assert.equal(sessionCalls, 1);
  assert.equal(auth.state.user.id, 'account-a');
});

test('访客与两个账号的浏览器草稿分开，切换后可恢复各自内容', () => {
  const map = new Map();
  const storage = { getItem: key => map.get(key) ?? null, setItem: (key, value) => map.set(key, value) };
  const guestStore = accountDraftStorage(storage);
  const a = accountDraftStorage(storage, 'a'), b = accountDraftStorage(storage, 'b');
  const drafts = [createSampleDraft(), createSampleDraft(), createSampleDraft()];
  drafts[0].title = '访客的故事'; drafts[1].title = '账号 A 的故事'; drafts[2].title = '账号 B 的故事';
  [guestStore, a, b].forEach((store, index) => assert.equal(saveDraft(store, drafts[index], null).status, 'saved'));
  assert.equal(loadDraft(guestStore).draft.title, '访客的故事');
  assert.equal(loadDraft(accountDraftStorage(storage, 'a')).draft.title, '账号 A 的故事');
  assert.equal(loadDraft(accountDraftStorage(storage, 'b')).draft.title, '账号 B 的故事');
  assert.equal(accountDraftStorage(null, 'a'), null);
});

test('会话过期后的显式重新登录不会在验证成功前清空原账号与编辑器', async () => {
  let sessions=0, attempts=0;
  const auth=createAuthClient(async(url,options)=>{
    if(url.endsWith('/session'))return response(++sessions===1?signedIn:{...guest,csrfToken:'renewed'});
    if(++attempts===1)return response({error:'会话已失效'},401);
    assert.equal(auth.state.user.id,'account-a');
    assert.equal(options.headers['X-XSRF-TOKEN'],'renewed');
    return response(signedIn);
  });
  await auth.refresh();assert.equal(await auth.authenticate('login',{username:'artist_a',password:'correct-password'}),true);
  assert.equal(auth.state.user.id,'account-a');assert.equal(attempts,2);
});
