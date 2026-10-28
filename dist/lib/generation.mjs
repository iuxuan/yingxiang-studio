import { artworks } from './data.mjs';

export function validateRequest(input) {
  const prompt = typeof input?.prompt === 'string' ? input.prompt.trim() : '';
  if (!prompt) throw new Error('先写下你想看到的画面吧。');
  if (prompt.length > 1200) throw new Error('画面描述请保持在 1200 字以内。');
  if (!['1:1', '3:4', '4:3', '16:9'].includes(input.ratio)) throw new Error('请选择支持的画幅。');
  if (![1, 2, 4].includes(input.count)) throw new Error('请选择 1、2 或 4 张图片。');
  if (!['photo', 'illustration', 'dream', 'architecture'].includes(input.style)) throw new Error('请选择支持的风格。');
  return { ...input, prompt };
}

function pause(ms, signal) {
  return new Promise((resolve, reject) => {
    const abort = () => { clearTimeout(timer); reject(new DOMException('已取消', 'AbortError')); };
    if (signal?.aborted) return reject(new DOMException('已取消', 'AbortError'));
    const timer = setTimeout(() => { signal?.removeEventListener('abort', abort); resolve(); }, ms);
    signal?.addEventListener('abort', abort, { once: true });
  });
}

// The demo provider returns existing artwork IDs. It never claims to infer an image from the prompt.
// A real provider should implement this same request/result contract on a server after vendor selection.
export async function generateDemo(input, { signal, delay = 1600 } = {}) {
  const request = validateRequest(input);
  await pause(delay, signal);
  const preferred = artworks.filter(item => item.category === request.style);
  const ordered = [...preferred, ...artworks.filter(item => item.category !== request.style)];
  return {
    id: globalThis.crypto.randomUUID(), mode: 'demo', createdAt: new Date().toISOString(),
    prompt: request.prompt, negativePrompt: request.negativePrompt || '', style: request.style,
    ratio: request.ratio, count: request.count,
    imageIds: ordered.slice(0, request.count).map(item => item.id)
  };
}
