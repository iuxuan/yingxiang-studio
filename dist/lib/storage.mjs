const KEY = 'yingxiang.workspace.v1';
const empty = () => ({ favorites: [], history: [] });
const knownIds = new Set(['forest', 'architecture', 'jellyfish', 'astronaut']);
export function loadWorkspace(storage) {
  try {
    const parsed = JSON.parse(storage?.getItem(KEY) || 'null');
    if (!parsed || typeof parsed !== 'object') return empty();
    return {
      favorites: [...new Set((Array.isArray(parsed.favorites) ? parsed.favorites : []).filter(id => knownIds.has(id)))],
      history: (Array.isArray(parsed.history) ? parsed.history : []).filter(record => record && typeof record.id === 'string'
        && typeof record.prompt === 'string' && typeof record.createdAt === 'string' && Number.isFinite(Date.parse(record.createdAt))
        && Array.isArray(record.imageIds) && record.imageIds.length > 0 && record.imageIds.every(id => knownIds.has(id))
        && ['1:1', '3:4', '4:3', '16:9'].includes(record.ratio) && [1, 2, 4].includes(record.count)
        && ['photo', 'illustration', 'dream', 'architecture'].includes(record.style)
        && record.mode === 'demo').slice(0, 50)
    };
  } catch { return empty(); }
}
export function saveWorkspace(storage, workspace) {
  try {
    storage.setItem(KEY, JSON.stringify({ favorites: workspace.favorites, history: workspace.history.slice(0, 50) }));
    return true;
  } catch { return false; }
}
