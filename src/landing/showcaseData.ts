import type { StylePreset } from '../comic/draft.ts';
import type { ReadingPreset } from '../comic/reading.ts';

export interface HeroWallColumn {
  direction: 'up' | 'down';
  duration: string;
  tiles: string[];
}

export interface StyleShowcaseItem {
  id: StylePreset;
  readingPreset: ReadingPreset;
  name: string;
  shortName: string;
  badge: string;
  tagline: string;
  description: string;
  cardImage: string;
  specs: string[];
  pages: {
    label: string;
    src: string;
    caption: string;
  }[];
}

export interface StudioFrameTab {
  id: string;
  label: string;
  subtitle: string;
  src: string;
  step: 'characters' | 'storyboard' | 'reader' | 'story';
}

export interface GalleryCard {
  id: string;
  title: string;
  styleName: string;
  stylePreset: StylePreset;
  readingPreset: ReadingPreset;
  tag: string;
  src: string;
  aspect: 'page' | 'strip' | 'wide';
}

export interface FaqItem {
  q: string;
  a: string;
}

export interface PromptPreset {
  id: string;
  label: string;
  prompt: string;
  stylePreset: StylePreset;
  readingPreset: ReadingPreset;
}

export const heroWallColumns: HeroWallColumn[] = [
  {
    direction: 'up',
    duration: '34s',
    tiles: [
      '/assets/showcase/wall/cn-page-1.jpg',
      '/assets/showcase/wall/jp-page-1.jpg',
      '/assets/showcase/wall/3d-page-1.jpg',
      '/assets/showcase/wall/view-front.jpg',
    ],
  },
  {
    direction: 'down',
    duration: '42s',
    tiles: [
      '/assets/showcase/wall/kr-strip-1.jpg',
      '/assets/showcase/wall/3d-page-2.jpg',
      '/assets/showcase/wall/jp-page-3.jpg',
      '/assets/showcase/wall/prop-visible.jpg',
    ],
  },
  {
    direction: 'up',
    duration: '38s',
    tiles: [
      '/assets/showcase/wall/cn-page-3.jpg',
      '/assets/showcase/wall/view-left.jpg',
      '/assets/showcase/wall/jp-page-2.jpg',
      '/assets/showcase/wall/3d-page-3.jpg',
    ],
  },
  {
    direction: 'down',
    duration: '46s',
    tiles: [
      '/assets/showcase/wall/kr-strip-3.jpg',
      '/assets/showcase/wall/prop-occluded.jpg',
      '/assets/showcase/wall/cn-page-1.jpg',
      '/assets/showcase/wall/view-back.jpg',
    ],
  },
  {
    direction: 'up',
    duration: '36s',
    tiles: [
      '/assets/showcase/wall/jp-page-1.jpg',
      '/assets/showcase/wall/3d-page-1.jpg',
      '/assets/showcase/wall/kr-strip-1.jpg',
      '/assets/showcase/wall/cn-page-3.jpg',
    ],
  },
];

export const promptPresets: PromptPreset[] = [
  {
    id: 'campus-club',
    label: '银杏道摄影社招新',
    prompt: '午后的银杏大道落满金叶。大一新生林川在摄影社招新摊前绕了两圈不敢开口，学姐沈知夏放下复古银黑相机笑着递出一张传单，邀他趁落日还没散去一起去操场边试拍第一张胶片。',
    stylePreset: 'CN_COLOR_CLEARLINE',
    readingPreset: 'CN_PAGE',
  },
  {
    id: 'rainy-convenience',
    label: '雨夜便利店重逢',
    prompt: '暴雨突袭的深夜便利店，窗外霓虹在玻璃上拉出光痕。两个曾经在社团并肩画画的旧友在热饮柜前偶遇，一罐温热的玉米浓汤把尘封三年的约定重新打开。',
    stylePreset: 'KR_COLOR_WEBTOON',
    readingPreset: 'KR_STRIP',
  },
  {
    id: 'rooftop-sunset',
    label: '天台黑白青春独白',
    prompt: '放学后的教学楼天台，风吹起白色衬衫与乐谱纸。主角按下旧磁带录音机的播放键，在夕阳与铁丝网的剪影里，说出了整个学期都没来得及讲完的话。',
    stylePreset: 'JP_MONO_TONE',
    readingPreset: 'JP_PAGE',
  },
];

export const styleShowcases: StyleShowcaseItem[] = [
  {
    id: 'CN_COLOR_CLEARLINE',
    readingPreset: 'CN_PAGE',
    name: '国漫清线彩页',
    shortName: '国漫彩页',
    badge: '左到右翻页',
    tagline: '干净勾线与温暖阳光，适合青春与日常故事',
    description: '线条清晰利落，色彩明快自然。默认按左到右翻页排版，可直接导出成册 PDF 或高清分镜单页。',
    cardImage: '/assets/showcase/cn-page-1.jpg',
    specs: ['左到右翻页排版', '画外独立对白层', '高清 PNG 与多页 PDF'],
    pages: [
      { label: '开场页', src: '/assets/showcase/cn-page-1.jpg', caption: '午后银杏道开场与招新对话' },
      { label: '收尾页', src: '/assets/showcase/cn-page-3.jpg', caption: '落日银杏道并肩收尾' },
    ],
  },
  {
    id: 'KR_COLOR_WEBTOON',
    readingPreset: 'KR_STRIP',
    name: '韩漫细线条漫',
    shortName: '韩漫条漫',
    badge: '手机竖屏长条',
    tagline: '柔和光影与纵向呼吸留白，适合手机上下滑读',
    description: '根据对白节奏和镜头停顿自动拉开纵向留白，手机端一滑到底，支持一键导出整话长图。',
    cardImage: '/assets/showcase/kr-strip-1.jpg',
    specs: ['自动纵向节奏留白', '手机单手顺滑连读', '一键导出整话长图'],
    pages: [
      { label: '前段', src: '/assets/showcase/kr-strip-1.jpg', caption: '柔和光影与竖屏滑读节奏' },
      { label: '尾段', src: '/assets/showcase/kr-strip-3.jpg', caption: '转场留白与本话收尾' },
    ],
  },
  {
    id: 'JP_MONO_TONE',
    readingPreset: 'JP_PAGE',
    name: '日漫黑白网点',
    shortName: '日漫黑白',
    badge: '右到左翻页',
    tagline: '纯粹黑白墨线与网点纸质感，还原纸质单行本',
    description: '专注黑白墨线与网点层次，不混入杂色。翻页自动按传统日漫从右向左排布，同一格多句台词依然顺畅连读。',
    cardImage: '/assets/showcase/jp-page-1.jpg',
    specs: ['纯粹黑白网点质感', '传统右到左翻页', '同格多句对白顺读'],
    pages: [
      { label: '第 01 页', src: '/assets/showcase/jp-page-1.jpg', caption: '右到左格序与双人对话' },
      { label: '第 02 页', src: '/assets/showcase/jp-page-2.jpg', caption: '网点特写与人物神态' },
      { label: '第 03 页', src: '/assets/showcase/jp-page-3.jpg', caption: '并肩走入银杏道深处' },
    ],
  },
  {
    id: 'ANIME_3D',
    readingPreset: 'CN_PAGE',
    name: '3D 半写实二次元',
    shortName: '3D 半写实',
    badge: '四视图角色锁定',
    tagline: '立体电影光影，转头、背影与换装都不走样',
    description: '结合正、左、背、右四张单人参考图，无论是特写侧脸、同向背影还是中途换装，都能一眼认出同一位主角。',
    cardImage: '/assets/showcase/3d-page-1.jpg',
    specs: ['正左背右四向参考', '支持单格独立换装', '电影景深与体积光'],
    pages: [
      { label: '第 01 页', src: '/assets/showcase/3d-page-1.jpg', caption: '银杏道开场，人物造型跨格一致' },
      { label: '第 02 页', src: '/assets/showcase/3d-page-2.jpg', caption: '递出传单特写与复古相机细节' },
      { label: '第 03 页', src: '/assets/showcase/3d-page-3.jpg', caption: '背面视角与街道空间自然衔接' },
    ],
  },
];

export const studioFrameTabs: StudioFrameTab[] = [
  {
    id: 'characters',
    label: '角色四视图',
    subtitle: '录入外观与正左背右参考图，后续每一格自动按镜头朝向取用。',
    src: '/assets/showcase/studio-characters.jpg',
    step: 'characters',
  },
  {
    id: 'anchors',
    label: '场景与道具',
    subtitle: '把常用场景与关键道具加入清单，按格切换可见或遮挡状态。',
    src: '/assets/showcase/studio-anchors.jpg',
    step: 'storyboard',
  },
  {
    id: 'reader',
    label: '沉浸阅读器',
    subtitle: '随时在国漫彩页、韩漫长条与日漫翻页间切换试读，改字无需重画。',
    src: '/assets/showcase/studio-reader.jpg',
    step: 'reader',
  },
  {
    id: 'export',
    label: '高清导出',
    subtitle: '直接导出长条大图、分页图片与多页 PDF，支持整包下载留存。',
    src: '/assets/showcase/studio-export.jpg',
    step: 'reader',
  },
];

export const galleryRowA: GalleryCard[] = [
  { id: 'g-cn-1', title: '银杏道初遇 · 开场页', styleName: '国漫清线彩页', stylePreset: 'CN_COLOR_CLEARLINE', readingPreset: 'CN_PAGE', tag: '国漫彩页', src: '/assets/showcase/cn-page-1.jpg', aspect: 'page' },
  { id: 'g-jp-1', title: '招新摊位 · 右翻页漫', styleName: '日漫黑白网点', stylePreset: 'JP_MONO_TONE', readingPreset: 'JP_PAGE', tag: '日漫黑白', src: '/assets/showcase/jp-page-1.jpg', aspect: 'page' },
  { id: 'g-3d-1', title: '摄影社午后 · 立体光影', styleName: '3D 半写实二次元', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '3D 半写实', src: '/assets/showcase/3d-page-1.jpg', aspect: 'page' },
  { id: 'g-kr-1', title: '学姐先开口 · 竖屏长条', styleName: '韩漫细线条漫', stylePreset: 'KR_COLOR_WEBTOON', readingPreset: 'KR_STRIP', tag: '韩漫条漫', src: '/assets/showcase/kr-strip-1.jpg', aspect: 'page' },
  { id: 'g-cn-3', title: '把下一话留给日落', styleName: '国漫清线彩页', stylePreset: 'CN_COLOR_CLEARLINE', readingPreset: 'CN_PAGE', tag: '落日收尾', src: '/assets/showcase/cn-page-3.jpg', aspect: 'page' },
];

export const galleryRowB: GalleryCard[] = [
  { id: 'g-front', title: '正面招呼 · 角色锁定', styleName: '3D 半写实二次元', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '正面视角', src: '/assets/showcase/view-front.jpg', aspect: 'wide' },
  { id: 'g-jp-3', title: '银杏道同向背影 · 收尾页', styleName: '日漫黑白网点', stylePreset: 'JP_MONO_TONE', readingPreset: 'JP_PAGE', tag: '黑白网点', src: '/assets/showcase/jp-page-3.jpg', aspect: 'page' },
  { id: 'g-prop-v', title: '侧面近景 · 相机保持一致', styleName: '3D 半写实二次元', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '道具可见', src: '/assets/showcase/prop-visible.jpg', aspect: 'wide' },
  { id: 'g-3d-3', title: '走出摊位 · 暮色尾页', styleName: '3D 半写实二次元', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '空间衔接', src: '/assets/showcase/3d-page-3.jpg', aspect: 'page' },
  { id: 'g-prop-o', title: '背影行走 · 自然遮挡相机', styleName: '3D 半写实二次元', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '背影连贯', src: '/assets/showcase/prop-occluded.jpg', aspect: 'wide' },
];

export const faqItems: FaqItem[] = [
  {
    q: '不会画画也能做出角色不崩脸的短篇漫画吗？',
    a: '可以。你只需填好角色外观并确认正面、侧面、背面参考图，画每一格时系统会自动匹配对应角度，中途单独换一套衣服也能认出是同一个人。',
  },
  {
    q: '改台词或者换阅读版式，需要重新花钱画图吗？',
    a: '完全不用。对白、旁白和音效都独立保存在画面之外，随时改字、调顺序，或者在条漫与翻页版式之间切换，都不会重新生成底图。',
  },
  {
    q: '某一格画面不满意怎么办？要整篇重来吗？',
    a: '只重画那一格就行。新生成的候选图会和当前画面并排对比，满意再采用；也支持直接上传自己修好的图片，采用后还能一键退回上一张。',
  },
  {
    q: '可以导出哪些格式？发手机或打印方便吗？',
    a: '支持导出适合手机分享的整话长条 PNG、单页高清 PNG，以及带书签的多页 PDF。中文台词会自动换行排版，不遮挡主角脸部。',
  },
  {
    q: '我的草稿和图片保存在哪里？换电脑会丢吗？',
    a: '未登录时草稿保存在当前浏览器；登录账号后作品与图片自动云端同步，换设备登录即可继续编辑，也可以随时打包下载完整 .zip 备份到本地。',
  },
  {
    q: '手机和平板上能直接看稿或改字吗？',
    a: '可以。创作台与阅读器都适配了手机和窄屏触控，支持左右滑动翻页、双指放大细节，随时随地都能微调台词。',
  },
];
