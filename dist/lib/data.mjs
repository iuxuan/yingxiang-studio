export const styles = [
  { id: 'all', label: '全部' },
  { id: 'photo', label: '写实摄影', color: '#e9f0e9', symbol: 'camera', description: '光影之间，捕捉真实质感' },
  { id: 'illustration', label: '动漫插画', color: '#fff0dd', symbol: 'sun', description: '给故事一个鲜活的模样' },
  { id: 'dream', label: '梦境艺术', color: '#e9edf9', symbol: 'sparkles', description: '让不可能，成为可能' },
  { id: 'architecture', label: '建筑空间', color: '#fce7df', symbol: 'architecture', description: '构筑一处理想中的所在' }
];

export const artworks = [
  {
    id: 'forest', title: '把家安在森林深处', category: 'photo', image: './assets/forest.png',
    prompt: '在薄雾笼罩的翡翠森林深处，一座木质与玻璃构成的小屋悬于古树之间，细窄的栈桥通向门口，晨光穿过树冠，青苔细节丰富，电影感建筑摄影，安静而温暖。',
    color: '#607c66', ratio: '3:4', tag: '森林秘境'
  },
  {
    id: 'architecture', title: '夏日，经过一扇橘色的门', category: 'architecture', image: './assets/architecture.png',
    prompt: '地中海边的珊瑚橘色极简建筑，高大的圆形拱门与纯白阶梯，远处是平静的蓝绿色海面，一棵小柏树，明亮夏日阳光，几何构图，建筑杂志摄影。',
    color: '#db794e', ratio: '4:5', tag: '空间想象'
  },
  {
    id: 'jellyfish', title: '深蓝之下，仍有星光', category: 'dream', image: './assets/jellyfish.png',
    prompt: '深蓝海洋里，一只半透明的水母发出珍珠般的光芒，细长触须缓缓漂浮，青蓝与浅粉色微光交织，周围是漂浮的荧光粒子，梦幻而细腻的水下艺术摄影。',
    color: '#233b67', ratio: '3:4', tag: '深海梦游'
  },
  {
    id: 'astronaut', title: '今天也在宇宙里散步', category: 'illustration', image: './assets/astronaut.png',
    prompt: '穿着象牙白宇航服的宇航员站在一片黄色与白色雏菊花海中，桃色晚霞铺满天空，远方悬着一颗带环的星球，复古未来主义插画，柔和水粉笔触，温暖、自由、充满想象力。',
    color: '#d4a87a', ratio: '4:5', tag: '宇宙来信'
  }
];

export function getArtwork(id) { return artworks.find(item => item.id === id); }
export function styleLabel(id) { return styles.find(style => style.id === id)?.label || '自由创作'; }
export function filterArtworks({ category = 'all', query = '', favoriteIds = null } = {}) {
  const term = query.trim().toLocaleLowerCase();
  return artworks.filter(item => (category === 'all' || item.category === category)
    && (!favoriteIds || favoriteIds.includes(item.id))
    && (!term || `${item.title} ${item.prompt} ${item.tag} ${styleLabel(item.category)}`.toLocaleLowerCase().includes(term)));
}
