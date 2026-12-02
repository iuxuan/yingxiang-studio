import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'vite';
import { createSSRApp, h } from 'vue';
import { renderToString } from '@vue/server-renderer';
import { createAuthClient } from '../src/auth/client.ts';
import { createProjectClient } from '../src/projects/client.ts';
import { createProjectState } from '../src/projects/state.ts';
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';

const signedIn = { user: { id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', username: 'artist_backup' }, csrfToken: 'csrf-backup-1' };
const jsonRes = (body, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

test('完整备份导出、导入与项目/参考照/锚定可控删除客户端与状态管理', async () => {
  const sample = createCampusSampleDraft();
  sample.version = 2;
  const importedDraft = structuredClone(sample);
  importedDraft.id = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
  importedDraft.version = 1;
  const afterRefDelete = structuredClone(importedDraft);
  afterRefDelete.version = 2;
  const afterAnchorDelete = structuredClone(importedDraft);
  afterAnchorDelete.version = 3;

  const calls = [];
  const auth = createAuthClient(async (url, options) => {
    if (url.endsWith('/session')) return jsonRes(signedIn);
    calls.push({ url, method: options?.method, headers: options?.headers });
    if (url.endsWith('/backup') && options?.method === 'GET') {
      assert.equal(options.headers['X-Account-ID'], signedIn.user.id);
      return new Response(new Uint8Array([0x50, 0x4b, 0x05, 0x06]), {
        status: 200,
        headers: {
          'Content-Type': 'application/zip',
          'Content-Disposition': 'attachment; filename="yingxiang-backup-test-v2.zip"',
        },
      });
    }
    if (url === '/api/projects/import' && options?.method === 'POST') {
      const req = new Request(`http://127.0.0.1${url}`, options);
      assert.match(req.headers.get('content-type') || '', /^multipart\/form-data; boundary=/);
      assert.equal(req.headers.get('x-xsrf-token'), signedIn.csrfToken);
      const form = await req.formData();
      assert.equal(form.get('archive').name, 'comic.zip');
      return jsonRes({ project: importedDraft, importedAssets: 5, sourceProjectId: sample.id, sourceVersion: 2 }, 201);
    }
    if (url.endsWith('/references') && options?.method === 'DELETE') {
      assert.equal(options.headers['X-XSRF-TOKEN'], signedIn.csrfToken);
      return jsonRes({ project: afterRefDelete, removedFiles: 6, note: '已删除参考照' }, 200);
    }
    if (url.includes('/anchors/') && options?.method === 'DELETE') {
      return jsonRes({ project: afterAnchorDelete, removedFiles: 1, note: '已删除场景参考' }, 200);
    }
    if (url === `/api/projects/${importedDraft.id}` && options?.method === 'DELETE') {
      return jsonRes({ deleted: true, projectId: importedDraft.id, removedReferenceFiles: 6, removedPanelImages: 2, note: '已删除项目' }, 200);
    }
    throw new Error(`unexpected ${options?.method} ${url}`);
  });

  await auth.refresh();
  const state = createProjectState(createProjectClient(auth));

  const exported = await state.exportBackup(sample.id);
  assert.ok(exported);
  assert.equal(exported.filename, 'yingxiang-backup-test-v2.zip');
  assert.equal(exported.blob.size, 4);

  const file = new File([new Uint8Array([0x50, 0x4b, 0x05, 0x06])], 'comic.zip', { type: 'application/zip' });
  const imported = await state.importBackup(file);
  assert.ok(imported);
  assert.equal(imported.importedAssets, 5);
  assert.equal(state.state.id, importedDraft.id);
  assert.equal(state.state.version, 1);
  assert.equal(state.state.projects.length, 1);

  const refDeleted = await state.deleteCharacterReferences(importedDraft.id, importedDraft.characters[0].id);
  assert.ok(refDeleted);
  assert.equal(refDeleted.removedFiles, 6);
  assert.equal(state.state.version, 2);

  const anchorDeleted = await state.deleteAnchor(importedDraft.id, 'cccccccc-cccc-4ccc-8ccc-cccccccccccc');
  assert.ok(anchorDeleted);
  assert.equal(anchorDeleted.removedFiles, 1);
  assert.equal(state.state.version, 3);

  const projDeleted = await state.removeProject(importedDraft.id);
  assert.ok(projDeleted);
  assert.equal(projDeleted.deleted, true);
  assert.equal(state.state.id, '');
  assert.equal(state.state.projects.length, 0);
});

test('LocalReferencePreview 与 GenerationAnchors 组件在含删除控件时 SSR 安全', async () => {
  const server = await createServer({ server: { middlewareMode: true, hmr: false, ws: false }, appType: 'custom' });
  try {
    const { default: LocalReferencePreview } = await server.ssrLoadModule('/src/comic/components/LocalReferencePreview.vue');
    const { default: GenerationAnchors } = await server.ssrLoadModule('/src/comic/components/GenerationAnchors.vue');
    const { authKey } = await server.ssrLoadModule('/src/auth/context.ts');
    const { projectActionsKey } = await server.ssrLoadModule('/src/projects/context.ts');
    const { createCampusSampleDraft } = await server.ssrLoadModule('/src/comic/campusSample.ts');

    const draft = createCampusSampleDraft();
    draft.characters[0].versions = [{
      id: crypto.randomUUID(),
      imageId: crypto.randomUUID(),
      name: draft.characters[0].name,
      appearance: draft.characters[0].appearance,
      costume: draft.characters[0].costume,
      traits: draft.characters[0].traits,
    }];
    draft.anchors = [{
      id: crypto.randomUUID(),
      kind: 'PROP',
      name: '复古相机',
      imageId: crypto.randomUUID(),
      description: '银黑机身',
    }];

    const refApp = createSSRApp({
      render: () => h(LocalReferencePreview, { character: draft.characters[0], projectId: draft.id, projectSaved: true }),
    });
    refApp.provide(authKey, { state: { user: signedIn.user, busy: false } });
    refApp.provide(projectActionsKey, { deleteCharacterReferences: async () => null, deleteAnchor: async () => null });
    const refHtml = await renderToString(refApp);
    assert.ok(refHtml.includes('删除角色参考照'));

    const anchorApp = createSSRApp({
      render: () => h(GenerationAnchors, { draft, panel: draft.panels[0] }),
    });
    anchorApp.provide(authKey, { state: { user: signedIn.user, busy: false } });
    const anchorHtml = await renderToString(anchorApp);
    assert.ok(anchorHtml.includes('aria-label="删除参考 复古相机"'));
  } finally {
    await server.close();
  }
});
