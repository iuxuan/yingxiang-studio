import { activeCharacterVersion, referenceViews, shotOptions, styleOptions, type CharacterVersion, type ComicDraft, type Panel, type ReferenceView } from './draft.ts';
import { panelAnchors } from './anchors.ts';

/** Explicit selection wins; only clear camera descriptions are inferred. */
export function referenceViewFor(panel: Pick<Panel, 'angle' | 'referenceView'>): ReferenceView {
  if (panel.referenceView) return panel.referenceView;
  if (/背面|正后方|身后|后方跟拍/.test(panel.angle)) return 'BACK';
  if (/左侧面|左侧近景|左侧取景/.test(panel.angle)) return 'LEFT';
  if (/右侧面|右侧近景|右侧取景/.test(panel.angle)) return 'RIGHT';
  return 'FRONT';
}

export function bodyReferenceImage(version: CharacterVersion, panel: Panel) {
  const view = referenceViews.find(view => view.id === referenceViewFor(panel))!;
  return version[view.field] || version.turnaroundImageId;
}

export function panelReferences(draft: ComicDraft, panel: Panel) {
  return draft.characters.filter(character => panel.characterIds.includes(character.id)).flatMap(character => {
    const version = activeCharacterVersion(character);
    return version ? [{ characterId: character.id, versionId: version.id,
      ...(version.frontImageId ? { view: referenceViewFor(panel),
        ...(referenceViewFor(panel) !== 'FRONT' ? { singleView: true } : {}) } : {}) }] : [];
  });
}

export function buildPanelPrompt(draft: ComicDraft, panel: Panel) {
  const cast = draft.characters
    .filter(character => panel.characterIds.includes(character.id))
    .map(character => ({ character, version: activeCharacterVersion(character) }));
  const style = styleOptions.find(option => option.id === draft.stylePreset)?.name;
  const rendering = draft.stylePreset === 'ANIME_3D'
    ? '，3D 半写实二次元，保持参考图的立体五官、细致发丝、自然皮肤与衣料质感，柔和写实光影。保持成年人的自然身形与配饰'
    : draft.stylePreset === 'KR_COLOR_WEBTOON'
    ? '，二维韩式彩色条漫，线条细而清晰，杏仁眼和有层次的睫毛，头发以整块色面加高光表现，肤色与衣料用清晰色块及柔边阴影。按角色设定保留成人的自然身形和穿搭轮廓，含蓄的情绪用视线、姿态、嘴角和人物距离表现。保持服装完整并统一发型与配饰'
    : draft.stylePreset === 'CN_COLOR_CLEARLINE'
    ? '，二维国漫清线彩页，干净均匀的黑色勾线与明快温暖的赛璐珞平涂上色，柔和日光层次与清晰前后景空间感，人物五官清秀、神态生动自然。保持服装完整并统一发型与配饰'
    : draft.stylePreset === 'JP_MONO_TONE'
    ? '，传统日漫黑白页漫，纯黑白墨线与印刷网点纸质感，强对比涂黑与留白层次，严禁出现任何彩色或彩绘上色，通过排线、网点深浅和眼神传递情绪。保持服装完整并统一发型与配饰'
    : '';
  const shot = shotOptions.find(option => option.id === panel.shot)?.name;
  const castConstraint = cast.length === 1
    ? '全幅只出现这一名出场角色，对话对象在画外。不要添加其他人物，也不要复制同一角色。'
    : '';
  let referenceIndex = 0;
  const castText = cast.map(({ character, version }) => {
    const look = version ?? character;
    if (version?.turnaroundImageId || version?.frontImageId) {
      const view = referenceViewFor(panel);
      const singleView = version.frontImageId && view !== 'FRONT';
      let referenceRole;
      if (singleView) {
        referenceRole = `图${++referenceIndex}是${look.name}的${referenceViews.find(item => item.id === view)!.name}单人参考，以这个方向锁定人物身份、发型、身形和轮廓。${view === 'BACK' ? '只画后脑与背影，不转头看镜头' : '保持参考图的严格侧面方向，不转为正脸或四分之三侧脸'}`;
      } else {
        const face = ++referenceIndex;
        const body = ++referenceIndex;
        const bodyRole = version.frontImageId
          ? `图${body}是同一人的正面单人参考，只用于身形与此视角轮廓。两张图是同一人，不是两个出场人物`
          : `图${body}锁定身形与四向轮廓，不复制设定板里的重复人物或标题`;
        referenceRole = `图${face}锁定脸、发型和辨识特征（${look.appearance}，${look.traits}），${bodyRole}`;
      }
      return `${look.name}：${referenceRole}。只按这套分镜服装着装：${(panel.outfits?.find(outfit => outfit.characterId === character.id)?.costume ?? '').trim() || character.costume || '符合当前场景的日常服装'}。以本格服装为准，忽略参考图和身份描述里的衣着，也不复制参考图的排版或站姿`;
    }
    const description = [look.name, look.appearance, look.costume, look.traits].filter(Boolean).join('，');
    return version ? `参考图${++referenceIndex}对应${description}` : description;
  });
  const anchors = panelAnchors(draft, panel).filter(anchor => anchor.visibility === 'VISIBLE').map(anchor => {
    const image = ++referenceIndex;
    return anchor.kind === 'SCENE'
      ? `图${image}是无人物的场景参考「${anchor.name}」，按本格景别取景，保持道路、固定家具、材质、方位与光线：${anchor.description}。不要把场景参考当作额外分镜`
      : `图${image}只锁定道具「${anchor.name}」的外形、材质与连接关系：${anchor.description}。按本格动作与透视放置道具，不复制道具参考里的背景或衣物，不替换成其他型号`;
  });
  return [
    `原创漫画单格，横向 4:3，${style}${rendering}。只画一幅场景，不画角色设定板或多视图。画面没有文字、字母、标牌、海报、对白气泡或字幕，所有对白由外部文字层添加。${castConstraint}`,
    `景别：${shot}。视角：${panel.angle}。场景：${panel.scene}。主要动作：${panel.action}。情绪：${panel.emotion}。`,
    `连续性：${panel.continuity}。出场角色：${castText.join('；')}。`,
    ...anchors,
  ].join('\n');
}
