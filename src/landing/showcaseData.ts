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

// 5 vertical parallax columns for the kinetic Hero backdrop wall (each column loops seamlessly 2x in DOM).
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
    badge: 'L2R 左→右分页',
    tagline: '干净黑线与赛璐珞暖光，校园日常质感拉满',
    description: '均匀清晰的勾线配合温暖明快的色块层次，自动按左到右页漫编排格序，导出带中文书签与 L2R 装订标记的高清多页 PDF。',
    cardImage: '/assets/showcase/cn-page-1.jpg',
    specs: ['1792×1344 原图', '国漫 L2R 分页', '画外对白层', 'PNG / PDF 导出'],
    pages: [
      { label: '第 01 页（格 1–3）', src: '/assets/showcase/cn-page-1.jpg', caption: '真实方舟八格实测 · 午后银杏道开场与招新对话' },
      { label: '第 03 页（格 7–8）', src: '/assets/showcase/cn-page-3.jpg', caption: '真实方舟八格实测 · 落日银杏道并肩收尾' },
    ],
  },
  {
    id: 'KR_COLOR_WEBTOON',
    readingPreset: 'KR_STRIP',
    name: '韩漫细线条漫',
    shortName: '韩漫条漫',
    badge: '手机竖屏长条',
    tagline: '纤细柔美光影与情绪留白，为竖屏滑读而生',
    description: '纤细线条与柔和发丝高光，系统根据对话节拍、无对白停顿与转场自动拉开纵向呼吸留白，支持整话长条 PNG 与连续 PDF 导出。',
    cardImage: '/assets/showcase/kr-strip-1.jpg',
    specs: ['自动呼吸留白', '390px 手机零溢出', '1520×11610 长条 PNG', '连续条漫 PDF'],
    pages: [
      { label: '前段（格 1–3）', src: '/assets/showcase/kr-strip-1.jpg', caption: '真实韩漫条漫导出 · 柔和光影与竖屏阅读节奏' },
      { label: '尾段（格 7–8）', src: '/assets/showcase/kr-strip-3.jpg', caption: '真实韩漫条漫导出 · 转场留白与本话收束' },
    ],
  },
  {
    id: 'JP_MONO_TONE',
    readingPreset: 'JP_PAGE',
    name: '日漫黑白网点',
    shortName: '日漫黑白',
    badge: 'R2L 右→左装订',
    tagline: '纯正黑白墨线与印刷网点，零彩色泄漏',
    description: '严格约束黑白墨线、涂黑留白与网点纸质感；页漫自动采用右到左格序，同时保持同格多气泡从上到下自然连读。',
    cardImage: '/assets/showcase/jp-page-1.jpg',
    specs: ['0.00% 彩色像素泄漏', '日漫 R2L 装订', '多气泡顺排', '网点墨线质感'],
    pages: [
      { label: '第 01 页（R2L 格序）', src: '/assets/showcase/jp-page-1.jpg', caption: '真实日漫黑白实测 · 右到左格序与同格双气泡顺排' },
      { label: '第 02 页（网点特写）', src: '/assets/showcase/jp-page-2.jpg', caption: '真实日漫黑白实测 · 细腻网点纸颗粒与人物神态' },
      { label: '第 03 页（并肩背影）', src: '/assets/showcase/jp-page-3.jpg', caption: '真实日漫黑白实测 · 同向背影走入银杏道深处' },
    ],
  },
  {
    id: 'ANIME_3D',
    readingPreset: 'CN_PAGE',
    name: '3D 半写实二次元',
    shortName: '3D 半写实',
    badge: '四视图深度锚定',
    tagline: '电影级体积光影，正面/侧面/背影高度稳定',
    description: '结合角色脸部参考与正面、左侧、背面、右侧四视图单人参考，单格自由换装与多视角切换依然认得出是同一位主角。',
    cardImage: '/assets/showcase/3d-page-1.jpg',
    specs: ['独立四视图参考', '支持单格换装', '电影景深光影', '完整八格实测'],
    pages: [
      { label: '第 01 页（银杏道开场）', src: '/assets/showcase/3d-page-1.jpg', caption: '真实 3D 半写实八格实测 · 沈知夏多格人物辨识一致' },
      { label: '第 02 页（递传单特写）', src: '/assets/showcase/3d-page-2.jpg', caption: '真实 3D 半写实八格实测 · 角色特征与复古相机锚定' },
      { label: '第 03 页（落日尾声）', src: '/assets/showcase/3d-page-3.jpg', caption: '真实 3D 半写实八格实测 · 背面视角与银杏道空间衔接' },
    ],
  },
];

export const studioFrameTabs: StudioFrameTab[] = [
  {
    id: 'characters',
    label: '角色四视图锚定',
    subtitle: '管理脸部与正/左/背/右四视图版本，每格生成可追溯对应设定快照。',
    src: '/assets/showcase/studio-characters.jpg',
    step: 'characters',
  },
  {
    id: 'anchors',
    label: '场景与道具连续性',
    subtitle: '逐格勾选银杏道、复古相机等复用参考，并显式标记遮挡或可见状态。',
    src: '/assets/showcase/studio-anchors.jpg',
    step: 'storyboard',
  },
  {
    id: 'reader',
    label: '三版式沉浸阅读',
    subtitle: '独立阅读工作区支持国漫双页、韩漫长条与日漫右到左翻页及缩放。',
    src: '/assets/showcase/studio-reader.jpg',
    step: 'reader',
  },
  {
    id: 'export',
    label: 'PNG / PDF 一键导出',
    subtitle: '浏览器零依赖直接输出高清长条 PNG、分页 PNG 与 L2R/R2L 多页 PDF。',
    src: '/assets/showcase/studio-export.jpg',
    step: 'reader',
  },
];

export const galleryRowA: GalleryCard[] = [
  { id: 'g-cn-1', title: '银杏道初遇 · 第 01 页', styleName: '国漫清线彩页', stylePreset: 'CN_COLOR_CLEARLINE', readingPreset: 'CN_PAGE', tag: 'L2R 彩页', src: '/assets/showcase/cn-page-1.jpg', aspect: 'page' },
  { id: 'g-jp-1', title: '招新摊位 · 右到左页漫', styleName: '日漫黑白网点', stylePreset: 'JP_MONO_TONE', readingPreset: 'JP_PAGE', tag: 'R2L 黑白', src: '/assets/showcase/jp-page-1.jpg', aspect: 'page' },
  { id: 'g-3d-1', title: '摄影社午后 · 3D 样片', styleName: '3D 半写实', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '3D 实测', src: '/assets/showcase/3d-page-1.jpg', aspect: 'page' },
  { id: 'g-kr-1', title: '学姐先开口 · 韩漫条漫', styleName: '韩漫细线条漫', stylePreset: 'KR_COLOR_WEBTOON', readingPreset: 'KR_STRIP', tag: '竖屏条漫', src: '/assets/showcase/kr-strip-1.jpg', aspect: 'page' },
  { id: 'g-cn-3', title: '把下一话留给日落', styleName: '国漫清线彩页', stylePreset: 'CN_COLOR_CLEARLINE', readingPreset: 'CN_PAGE', tag: '落日尾页', src: '/assets/showcase/cn-page-3.jpg', aspect: 'page' },
];

export const galleryRowB: GalleryCard[] = [
  { id: 'g-front', title: '正面招呼 · 角色锚定', styleName: '3D 半写实', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '正面视角', src: '/assets/showcase/view-front.jpg', aspect: 'wide' },
  { id: 'g-jp-3', title: '银杏道同向背影 · 第 03 页', styleName: '日漫黑白网点', stylePreset: 'JP_MONO_TONE', readingPreset: 'JP_PAGE', tag: '黑白网点', src: '/assets/showcase/jp-page-3.jpg', aspect: 'page' },
  { id: 'g-prop-v', title: '侧面近景 · 相机道具锚定', styleName: '3D 半写实', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '道具可见', src: '/assets/showcase/prop-visible.jpg', aspect: 'wide' },
  { id: 'g-3d-3', title: '走出摊位 · 3D 尾页', styleName: '3D 半写实', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '空间衔接', src: '/assets/showcase/3d-page-3.jpg', aspect: 'page' },
  { id: 'g-prop-o', title: '背影行走 · 道具遮挡控制', styleName: '3D 半写实', stylePreset: 'ANIME_3D', readingPreset: 'CN_PAGE', tag: '背影连贯', src: '/assets/showcase/prop-occluded.jpg', aspect: 'wide' },
];

export const faqItems: FaqItem[] = [
  {
    q: '不会画画也能做出角色不崩脸的短篇漫画吗？',
    a: '可以。映想漫画把「角色外观设定 + 脸部/四视图参考版本」与分镜脚本解耦管理。每格绘图时服务端按本格镜头方向（正面/左侧/背面/右侧）自动匹配对应视角参考，并支持单独更换某一格的服装，大幅降低多格串脸问题。',
  },
  {
    q: '修改对白或调整阅读版式会重新扣费画图吗？',
    a: '完全不会。对白、旁白、音效与气泡排版作为独立文字层保存在图片之外，任意修改台词、增删排序或在国漫页漫 / 韩漫条漫 / 日漫页漫间切换，均不会触发任何 AI 绘图请求。',
  },
  {
    q: '单格画面不满意怎么办？需要整篇重画吗？',
    a: '只需重绘不满意的那一格。每次生成都会先进入「单格候选」，支持与当前图并排对照、手动上传外部修图 PNG/JPEG、确认采用，采用后若反悔还可一键「恢复上一张」。',
  },
  {
    q: '支持导出哪些格式？中文对白会不会乱码或裁切？',
    a: '支持导出高分辨率韩漫长条 PNG、国漫/日漫分页 PNG，以及零依赖多页 PDF（自动写入 UTF-16BE 中文标题与 /L2R 或 /R2L 装订方向）。对白默认排版在画外下方并经过自适应换行计算，确保中文清晰无截断。',
  },
  {
    q: '我的草稿、角色参考图和已生成的分镜图安全吗？如何备份？',
    a: '未登录时访客草稿保存在本地浏览器；登录后项目元数据存储在 PostgreSQL 数据库、图片资产持久化在私有 S3 对象存储中并按账号严格隔离。此外随时可一键下载包含剧本与全部图片、附带 SHA-256 校验清单的完整 .zip 项目备份包。',
  },
  {
    q: '手机端和平板能浏览与编辑吗？',
    a: '可以。工作台与独立沉浸式阅读器已针对 390px / 320px 窄屏做完整响应式适配，支持触控滑动翻页、双指缩放与单手条漫连读。',
  },
];
