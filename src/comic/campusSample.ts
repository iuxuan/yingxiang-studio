import { defaultTemplates } from './pageTemplates.ts';
import type { Character, Dialogue, ComicDraft, Panel } from './draft.ts';

// Pixel rectangles of the individual figures in the authored 1672×941 sheet.
// Titles, view labels and the enlarged face stay outside generation inputs.
export const zhixiaViewCrops = {
  FRONT: { x: 45, y: 56, width: 310, height: 814 },
  LEFT: { x: 365, y: 56, width: 210, height: 814 },
  BACK: { x: 582, y: 56, width: 275, height: 814 },
  RIGHT: { x: 862, y: 56, width: 230, height: 814 },
} as const;

export const campusAssets = {
  'campus-club': {
    atlas: '/assets/comic/campus-club-atlas.jpg',
    face: '/assets/comic/zhixia-anchor-face.jpg',
    turnaround: '/assets/comic/zhixia-turnaround.jpg',
  },
  'campus-club-3d': {
    atlas: '/assets/comic/campus-club-3d-atlas.jpg',
    face: '/assets/comic/zhixia-3d-face.jpg',
    turnaround: '/assets/comic/zhixia-3d-turnaround.jpg',
  },
} as const;

const beats: { narrative: string; shot: string; angle: string; action: string; emotion: string; speaker: number | null; line: string }[] = [
  { narrative: '在招新摊前停步', shot: 'ESTABLISHING', angle: '平视广角，摊位在右', action: '林川从左侧走过银杏道，在摄影社的招新摊前放慢脚步。沈知夏坐在桌后，手里拿着相机。两位社员站在她身后，见林川停下便相视一笑。', emotion: '想上前又犹豫', speaker: null, line: '我在这个摊位前，已经绕了两圈。' },
  { narrative: '学姐先开口', shot: 'MEDIUM', angle: '同侧平视，学姐在右', action: '知夏发现林川停在桌前，微微前倾，从右向左递出米白色传单，抬眼等他接。', emotion: '从容，带一点调侃', speaker: 0, line: '你在这儿绕了两圈。要进来看看吗？' },
  { narrative: '接过传单的停顿', shot: 'EXTREME_CLOSE_UP', angle: '桌边斜俯拍，保留左右方向', action: '林川从左伸手，握住传单空着的一角。知夏从右松开指尖。', emotion: '短暂的紧张', speaker: null, line: '我本来练过开场白。' },
  { narrative: '新生说出第一句话', shot: 'CLOSE_UP', angle: '林川左侧近景，向画面右侧看', action: '林川攥住传单，抬眼望向知夏，耳尖微红。', emotion: '紧张又认真', speaker: 1, line: '学姐，社团还招人吗？' },
  { narrative: '镜头落到相机上', shot: 'CLOSE_UP', angle: '桌面斜俯拍', action: '林川把传单暂放在桌沿，镜头停在米白传单和一旁的复古相机上。', emotion: '留出一拍', speaker: null, line: '' },
  { narrative: '学姐发出邀请', shot: 'CLOSE_UP', angle: '知夏右侧近景，向画面左侧看', action: '知夏稍稍侧过脸，视线停在林川脸上，嘴角轻轻一挑。银色月牙发夹映着午后的光。', emotion: '含笑试探', speaker: 0, line: '招啊。那你敢不敢跟我去拍日落？' },
  { narrative: '一起走出摊位', shot: 'MEDIUM', angle: '两人身后的跟拍', action: '知夏带着相机走上银杏道，林川把传单收进帆布袋，从她左边跟上。', emotion: '轻松、期待', speaker: 1, line: '现在就去？' },
  { narrative: '把下一话留给日落', shot: 'WIDE', angle: '从身后拉远，银杏道延伸至夕阳', action: '两人沿同一条路走向操场，影子被斜阳拉长。', emotion: '温暖、余韵', speaker: 0, line: '再晚一点，光就跑了。' },
];

// panelArtIndex maps the eight story frames to atlas tiles 8–15.
function frame(x: number, y: number, balloon?: Dialogue['balloon']) {
  return { crop: { x, y, zoom: 1 }, balloon };
}
function sampleBalloon(balloon?: Dialogue['balloon']) {
  return balloon ? { balloon: { ...balloon } } : {};
}

const staging = {
  'campus-club-3d': [
    frame(.5, .445, { x: .49, y: .245, shape: 'BOX' }),
    frame(.5, .44, { x: .275, y: .43, tailX: .656, tailY: .36 }),
    frame(.5, .49, { x: .37, y: .15, shape: 'BOX' }),
    frame(.52, .5, { x: .29, y: .81, tailX: .59, tailY: .636 }),
    frame(.5, .5),
    frame(.53, .5, { x: .32, y: .84, tailX: .49, tailY: .66 }),
    frame(.5, .5, { x: .17, y: .05, tailX: .315, tailY: .145 }),
    frame(.5, .53, { x: .76, y: .32, tailX: .624, tailY: .53 }),
  ],
  'campus-club': [
    frame(.5, .405, { x: .245, y: .545, shape: 'BOX' }),
    frame(.5, .51, { x: .27, y: .405, tailX: .632, tailY: .54 }),
    frame(.5, .49, { x: .61, y: .8, shape: 'BOX' }),
    frame(.54, .5, { x: .3, y: .825, tailX: .68, tailY: .625 }),
    frame(.5, .51),
    frame(.55, .5, { x: .34, y: .84, tailX: .397, tailY: .605 }),
    frame(.5, .5, { x: .17, y: .05, tailX: .218, tailY: .2 }),
    frame(.5, .59, { x: .73, y: .55, tailX: .595, tailY: .756 }),
  ],
};

export function createCampusSampleDraft(preset: keyof typeof campusAssets = 'campus-club-3d'): ComicDraft {
  const characters: Character[] = [
    {
      id: crypto.randomUUID(), name: '沈知夏', appearance: '22 岁的摄影社学姐，深栗色低马尾，杏仁眼，左侧戴银色月牙发夹。讲话时会先看着对方，常带一点似笑非笑的神情。',
      costume: '鼠尾草绿修身方领针织衫、炭灰高腰及膝裙、黑色不透肤连裤袜和短靴，带一台复古相机。', traits: '银色月牙发夹、深栗色低马尾、绿色方领针织衫',
      details: { age: '22', gender: '女', occupation: '摄影社招新负责人', summary: '擅长捕捉日常，也擅长用一句玩笑化解尴尬。', backstory: '大学四年级，习惯在傍晚拍校园。招新那天，她留意到一个已经在摊前走过两次的新生。', notes: '' },
    },
    {
      id: crypto.randomUUID(), name: '林川', appearance: '20 岁的大学新生，微卷短黑发，和陌生人说话时容易脸红。',
      costume: '深蓝外套、白色圆领衫，背米白帆布袋。', traits: '微卷黑发、深蓝外套、帆布袋',
      details: { age: '20', gender: '男', occupation: '大一新生', summary: '想加入摄影社，却为一句搭话练习了一整个下午。', backstory: '刚入学时用手机拍了许多校园风景。路过社团招新摊位，他想试着认识有相同爱好的人。', notes: '' },
    },
  ];
  if (preset === 'campus-club-3d') {
    Object.assign(characters[0]!, {
      appearance: '24 岁的成年摄影社学姐，黑色长卷发在发尾渐变为银灰色，灰色杏仁眼，左侧戴银色月牙发夹。鹅蛋脸，五官立体，腰线清晰，身材比例修长。',
      costume: '白色不透肤立领修身衬衫、黑色短款西装外套、高腰黑色百褶短裙、黑色不透肤连裤袜和黑色短靴，外出拍摄时带复古相机。',
      traits: '黑银渐变长卷发、灰色杏仁眼、左侧银色月牙发夹',
      details: {
        ...characters[0]!.details!, age: '24', occupation: '摄影社返校指导学姐',
        backstory: '毕业后从事摄影工作，傍晚常回校园取景。返校协助社团招新那天，她留意到一个已经在摊前走过两次的新生。',
      },
    });
  }
  const panels: Panel[] = beats.map((beat, index) => ({
    id: crypto.randomUUID(),
    narrative: beat.narrative,
    scene: index < 6 ? '校园摄影社招新摊 · 午后' : '校园银杏道 · 傍晚',
    shot: beat.shot,
    angle: beat.angle,
    action: beat.action,
    emotion: beat.emotion,
    characterIds: (index === 3 ? [characters[1]!] : index === 5 ? [characters[0]!] : characters).map(c => c.id),
    continuity: index < 6
      ? '林川始终在画面左侧，知夏在右侧。服装、月牙发夹、相机和招新传单保持一致。'
      : '沿同一条银杏道离开招新摊，林川在左、知夏在右。保留衣着、帆布袋和相机。',
    dialogues: [{ id: crypto.randomUUID(), speakerId: beat.speaker === null ? null : characters[beat.speaker]!.id, kind: beat.speaker === null ? 'NARRATION' : 'SPEECH', text: beat.line, ...sampleBalloon(staging[preset][index]!.balloon) }],
    letteringPlacement: 'BALLOON',
    crop: { ...staging[preset][index]!.crop },
    sketchIndex: index,
  }));
  return {
    schemaVersion: 1, id: crypto.randomUUID(), version: 1, updatedAt: new Date().toISOString(),
    title: '学姐，社团还招人吗？', storyBrief: '大学摄影社招新日。新生林川在摊位前来回犹豫，摄影社学姐沈知夏主动递出传单。一句本来准备了很久的搭话，变成两个人去拍日落的约定。',
    samplePreset: preset, stylePreset: preset === 'campus-club-3d' ? 'ANIME_3D' : 'KR_COLOR_WEBTOON', format: 'VERTICAL_STRIP', direction: 'TOP_TO_BOTTOM',
    characters, panels, pageTemplates: [...defaultTemplates],
  };
}
