import { activeCharacterVersion, shotOptions, styleOptions, type ComicDraft, type Panel } from './draft.ts';

export function buildPanelPrompt(draft: ComicDraft, panel: Panel) {
  const cast = draft.characters
    .filter(character => panel.characterIds.includes(character.id))
    .map(character => ({ character, version: activeCharacterVersion(character) }));
  const style = styleOptions.find(option => option.id === draft.stylePreset)?.name;
  const rendering = draft.stylePreset === 'ANIME_3D'
    ? '，3D 半写实二次元，保持参考图的立体五官、细致发丝、自然皮肤与衣料质感，柔和写实光影。保持成年人的自然身形与配饰'
    : draft.stylePreset === 'KR_COLOR_WEBTOON'
    ? '，二维韩式彩色条漫，线条细而清晰，杏仁眼和有层次的睫毛，头发以整块色面加高光表现，肤色与衣料用清晰色块及柔边阴影。按角色设定保留成人的自然身形和穿搭轮廓，含蓄的情绪用视线、姿态、嘴角和人物距离表现。保持服装完整并统一发型与配饰'
    : '';
  const shot = shotOptions.find(option => option.id === panel.shot)?.name;
  const castConstraint = cast.length === 1
    ? '全幅只出现这一名出场角色，对话对象在画外。不要添加其他人物，也不要复制同一角色。'
    : '';
  let referenceIndex = 0;
  const castText = cast.map(({ character, version }) => {
    const look = version ?? character;
    if (version?.turnaroundImageId) {
      const face = ++referenceIndex;
      const body = ++referenceIndex;
      return `${look.name}：图${face}锁定脸、发型和辨识特征（${look.appearance}，${look.traits}），图${body}锁定身形与四向轮廓。只按这套分镜服装着装：${(panel.outfits?.find(outfit => outfit.characterId === character.id)?.costume ?? '').trim() || character.costume || '符合当前场景的日常服装'}。以本格服装为准，忽略参考图和身份描述里的衣着，也不复制四视图的排版或站姿`;
    }
    const description = [look.name, look.appearance, look.costume, look.traits].filter(Boolean).join('，');
    return version ? `参考图${++referenceIndex}对应${description}` : description;
  });
  return [
    `原创漫画单格，横向 4:3，${style}${rendering}，无边框、文字、对白气泡。${castConstraint}`,
    `景别：${shot}。视角：${panel.angle}。场景：${panel.scene}。主要动作：${panel.action}。情绪：${panel.emotion}。`,
    `连续性：${panel.continuity}。出场角色：${castText.join('；')}。`,
  ].join('\n');
}
