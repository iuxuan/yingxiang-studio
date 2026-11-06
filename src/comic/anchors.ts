import type { AnchorSnapshot, ComicDraft, Panel } from './draft.ts';

/** Order is shared by the prompt numbering, server image inputs and saved snapshot. */
export function panelAnchors(draft: ComicDraft, panel: Panel): AnchorSnapshot[] {
  return (panel.anchorReferences ?? []).flatMap(selection => {
    const anchor = draft.anchors?.find(anchor => anchor.id === selection.anchorId);
    return anchor ? [{ id: anchor.id, kind: anchor.kind, name: anchor.name, imageId: anchor.imageId,
      description: anchor.description, visibility: selection.visibility }] : [];
  });
}

export function anchorSignature(anchors: AnchorSnapshot[]) {
  return JSON.stringify(anchors.map(anchor => [anchor.id, anchor.kind, anchor.name, anchor.imageId, anchor.description, anchor.visibility]));
}
