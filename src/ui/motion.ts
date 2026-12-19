import { onBeforeUnmount, ref, type Ref } from 'vue';

function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false;
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

/**
 * React Bits Magic Bento + Spotlight Card + Border Glow physics for Vue grids.
 * Tracks cursor with rAF lerp smoothing, illuminates border edges across
 * neighboring cards within proximity radius, and fires click ripple waves.
 */
export function useMagicBentoGrid(
  gridRef: Ref<HTMLElement | null>,
  options: { proximity?: number; smoothing?: number } = {},
) {
  const proximity = options.proximity ?? 140;
  const smoothing = options.smoothing ?? 0.22;

  let rafId = 0;
  let active = false;
  let targetX = -9999;
  let targetY = -9999;
  let currentX = -9999;
  let currentY = -9999;

  function applyCards(x: number, y: number, hovering: boolean) {
    const root = gridRef.value;
    if (!root) return;
    const cards = root.querySelectorAll<HTMLElement>('[data-bento-card]');
    cards.forEach(card => {
      const rect = card.getBoundingClientRect();
      const lx = x - rect.left;
      const ly = y - rect.top;

      // Shortest distance from pointer to card bounding box (0 when inside)
      const dx = Math.max(rect.left - x, 0, x - rect.right);
      const dy = Math.max(rect.top - y, 0, y - rect.bottom);
      const dist = Math.hypot(dx, dy);

      const glow = hovering ? Math.max(0, 1 - dist / proximity) : 0;
      const inside = hovering && dist === 0 ? 1 : 0;

      card.style.setProperty('--mx', `${lx.toFixed(1)}px`);
      card.style.setProperty('--my', `${ly.toFixed(1)}px`);
      card.style.setProperty('--glow', glow.toFixed(3));
      card.style.setProperty('--inside', String(inside));
    });
  }

  function tick() {
    rafId = 0;
    if (!active) return;

    currentX += (targetX - currentX) * smoothing;
    currentY += (targetY - currentY) * smoothing;
    applyCards(currentX, currentY, true);

    if (Math.hypot(targetX - currentX, targetY - currentY) > 0.35) {
      rafId = window.requestAnimationFrame(tick);
    }
  }

  function onPointerMove(event: PointerEvent) {
    if (prefersReducedMotion() || event.pointerType === 'touch') return;
    targetX = event.clientX;
    targetY = event.clientY;
    if (!active) {
      active = true;
      currentX = targetX;
      currentY = targetY;
      applyCards(currentX, currentY, true);
      return;
    }
    if (!rafId && typeof window !== 'undefined') {
      rafId = window.requestAnimationFrame(tick);
    }
  }

  function onPointerLeave() {
    active = false;
    if (rafId && typeof window !== 'undefined') {
      window.cancelAnimationFrame(rafId);
      rafId = 0;
    }
    applyCards(-9999, -9999, false);
  }

  function onCardClick(event: MouseEvent) {
    if (prefersReducedMotion()) return;
    const card = (event.currentTarget as HTMLElement | null);
    if (!card) return;
    const rect = card.getBoundingClientRect();
    card.style.setProperty('--ripple-x', `${(event.clientX - rect.left).toFixed(1)}px`);
    card.style.setProperty('--ripple-y', `${(event.clientY - rect.top).toFixed(1)}px`);
    card.classList.remove('is-rippling');
    // Force reflow so rapid clicks re-trigger wave cleanly
    void card.offsetWidth;
    card.classList.add('is-rippling');
    window.setTimeout(() => card.classList.remove('is-rippling'), 620);
  }

  onBeforeUnmount(() => {
    if (rafId && typeof window !== 'undefined') window.cancelAnimationFrame(rafId);
  });

  return { onPointerMove, onPointerLeave, onCardClick };
}

/**
 * React Bits Tilted Card + Glare Hover pointer handler.
 * Drives GPU-composited CSS variables (--rx, --ry, --gx, --gy, --px, --py, --tilting).
 */
export function useTiltHandlers(options: { maxTilt?: number; parallax?: number } = {}) {
  const maxTilt = options.maxTilt ?? 7.5;
  const parallax = options.parallax ?? 8;

  function onTiltMove(event: PointerEvent) {
    if (prefersReducedMotion() || event.pointerType === 'touch') return;
    const el = event.currentTarget as HTMLElement | null;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    if (!rect.width || !rect.height) return;

    const nx = (event.clientX - rect.left) / rect.width; // 0..1
    const ny = (event.clientY - rect.top) / rect.height; // 0..1
    const dx = nx - 0.5; // -0.5..0.5
    const dy = ny - 0.5;

    const rx = (-dy * 2 * maxTilt).toFixed(2);
    const ry = (dx * 2 * maxTilt).toFixed(2);

    el.style.setProperty('--rx', `${rx}deg`);
    el.style.setProperty('--ry', `${ry}deg`);
    el.style.setProperty('--gx', `${(nx * 100).toFixed(1)}%`);
    el.style.setProperty('--gy', `${(ny * 100).toFixed(1)}%`);
    el.style.setProperty('--px', `${(-dx * parallax).toFixed(1)}px`);
    el.style.setProperty('--py', `${(-dy * parallax).toFixed(1)}px`);
    el.style.setProperty('--tilting', '1');
  }

  function onTiltLeave(event: PointerEvent) {
    const el = event.currentTarget as HTMLElement | null;
    if (!el) return;
    el.style.setProperty('--rx', '0deg');
    el.style.setProperty('--ry', '0deg');
    el.style.setProperty('--px', '0px');
    el.style.setProperty('--py', '0px');
    el.style.setProperty('--tilting', '0');
  }

  return { onTiltMove, onTiltLeave };
}

/**
 * React Bits Magnet pull handler for primary CTAs.
 */
export function useMagnetHandlers(maxShift = 6) {
  function onMagnetMove(event: PointerEvent) {
    if (prefersReducedMotion() || event.pointerType === 'touch') return;
    const el = event.currentTarget as HTMLElement | null;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const dx = ((event.clientX - rect.left) / rect.width - 0.5) * 2;
    const dy = ((event.clientY - rect.top) / rect.height - 0.5) * 2;
    el.style.setProperty('--mag-x', `${(dx * maxShift).toFixed(1)}px`);
    el.style.setProperty('--mag-y', `${(dy * maxShift).toFixed(1)}px`);
  }

  function onMagnetLeave(event: PointerEvent) {
    const el = event.currentTarget as HTMLElement | null;
    if (!el) return;
    el.style.setProperty('--mag-x', '0px');
    el.style.setProperty('--mag-y', '0px');
  }

  return { onMagnetMove, onMagnetLeave };
}

/**
 * React Bits Dock wave proximity handler.
 * Smoothly elevates hovered pill and its neighbors based on horizontal distance.
 */
export function useDockWave(dockRef: Ref<HTMLElement | null>, radius = 155) {
  const activeIndex = ref<number | null>(null);

  function onDockMove(event: PointerEvent) {
    if (prefersReducedMotion() || event.pointerType === 'touch') return;
    const root = dockRef.value;
    if (!root) return;
    const items = root.querySelectorAll<HTMLElement>('[data-dock-item]');
    let closest = -1;
    let closestDist = Infinity;

    items.forEach((item, index) => {
      const rect = item.getBoundingClientRect();
      const center = rect.left + rect.width / 2;
      const dist = Math.abs(event.clientX - center);
      if (dist < closestDist) {
        closestDist = dist;
        closest = index;
      }
      // Cosine bell curve falloff (smooth like macOS/React Bits Dock)
      const norm = Math.max(0, 1 - dist / radius);
      const lift = Math.pow(Math.sin((norm * Math.PI) / 2), 1.6);
      item.style.setProperty('--dock-lift', lift.toFixed(3));
    });
    activeIndex.value = closest;
  }

  function onDockLeave() {
    activeIndex.value = null;
    const root = dockRef.value;
    if (!root) return;
    root.querySelectorAll<HTMLElement>('[data-dock-item]').forEach(item => {
      item.style.setProperty('--dock-lift', '0');
    });
  }

  return { activeIndex, onDockMove, onDockLeave };
}
