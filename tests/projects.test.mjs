import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createProjectState } from '../src/projects/state.ts';
import { createProjectClient } from '../src/projects/client.ts';
import { createAuthClient } from '../src/auth/client.ts';
import { createSampleDraft, isDraft } from '../src/comic/draft.ts';
const deferred = () => { let resolve; const promise = new Promise(r => { resolve = r; }); return {promise, resolve}; };
const response = (body, status = 200) => new Response(JSON.stringify(body), {status});

test('Go 与 TypeScript 使用同一份完整八格契约样例', () => {
  assert.equal(isDraft(JSON.parse(readFileSync(new URL('../backend/internal/project/testdata/draft.json', import.meta.url)))), true);
});
test('创建超时后的重试复用原请求，重试期间的新编辑不被误称已保存', async () => {
  const calls = []; let fail = true;
  const remote = createProjectState({save: async (draft, create) => { calls.push({draft: structuredClone(draft), create}); if(fail) throw new Error('timeout'); return {...draft, version:1}; }});
  const draft = createSampleDraft();
  assert.equal(await remote.save(draft), null);
  draft.title = '超时后的新编辑';fail = false;
  const retried = await remote.save(draft);
  assert.deepEqual(calls[0].draft, calls[1].draft);
  assert.notEqual(retried.snapshot.title, draft.title);
  assert.equal(remote.state.id, draft.id);
  await remote.save(draft);
  assert.equal(calls[2].create, false);
  assert.equal(calls[2].draft.title, '超时后的新编辑');
  assert.equal(calls[2].draft.version, 1);
});
test('修订冲突保留当前内容与预期版本，读取失败不切换项目', async () => {
  const remote = createProjectState({ load: async () => { throw new Error('离线'); }, save: async () => { throw new Error('已有新版本'); } });
  remote.state.id = 'existing';remote.state.version = 4;
  const draft=createSampleDraft();draft.title='保留这篇';
  assert.equal(await remote.save(draft),null);
  assert.equal(remote.state.version,4);assert.equal(draft.title,'保留这篇');assert.equal(remote.state.conflict,true);
  assert.equal(await remote.load('another'),null);assert.equal(remote.state.id,'existing');
});
test('同一时刻只能提交一次，账号切换后迟到响应不会生效', async () => {
  const wait=deferred();let calls=0;
  const remote=createProjectState({save:async d=>{calls++;await wait.promise;return d;}});
  const first=remote.save(createSampleDraft());assert.equal(await remote.save(createSampleDraft()),null);
  remote.dispose();wait.resolve();assert.equal(await first,null);assert.equal(remote.state.id,'');assert.equal(calls,1);
});
test('加载项目保留稳定 ID、对白和格序，分页去重且不改变当前编辑项目', async () => {
  const draft=createSampleDraft();draft.panels.reverse();draft.panels[0].dialogues.push({id:crypto.randomUUID(),speakerId:null,kind:'NARRATION',text:'最后一格先出现'});
  const item={id:draft.id,title:draft.title,version:3,updatedAt:draft.updatedAt};
  const remote=createProjectState({load:async()=>({...draft,version:3}),list:async cursor=>({projects:[item],nextCursor:cursor?'':'next'})});
  const reopened=await remote.load(draft.id);assert.deepEqual(reopened.panels,draft.panels);
  await remote.refresh();await remote.refresh(true);assert.equal(remote.state.projects.length,1);assert.equal(remote.state.version,3);
});
test('项目请求携带账号与 CSRF，401/409 不修改身份或伪造保存', async () => {
  const auth=createAuthClient(async(url,options)=>{
    if(url.endsWith('/session'))return response({user:{id:'account-a',username:'artist'},csrfToken:'csrf'});
    assert.equal(options.headers['X-Account-ID'],'account-a');assert.equal(options.headers['X-XSRF-TOKEN'],'csrf');
    return response({error:'已有新版本'},409);
  });
  await auth.refresh();const client=createProjectClient(auth);
  await assert.rejects(client.save(createSampleDraft(),false),/已有新版本/);
  assert.equal(auth.state.user.id,'account-a');
  auth.state.user={id:'account-b',username:'other'};
  await assert.rejects(client.list(),/账号状态已变化/);
});
test('失败的项目列表请求保留已有列表与当前项目', async () => {
  const remote=createProjectState({list:async()=>{throw new Error('connection refused');}});
  remote.state.projects=[{id:'kept',title:'已有漫画',version:1,updatedAt:'2026-11-02T00:00:00Z'}];remote.state.id='kept';
  assert.equal(await remote.refresh(),null);assert.equal(remote.state.projects[0].id,'kept');assert.equal(remote.state.id,'kept');
});

test('明确的输入拒绝允许修改后重试，不重复提交先前的无效创建快照', async () => {
  let first=true;const submitted=[];
  const remote=createProjectState({save:async d=>{submitted.push(d.title);if(first){first=false;throw Object.assign(new Error('标题不能为空'),{status:422});}return d;}});
  const draft=createSampleDraft();draft.title='';await remote.save(draft);
  draft.title='改好后的作品名字';assert.ok(await remote.save(draft));assert.deepEqual(submitted,['','改好后的作品名字']);
});
