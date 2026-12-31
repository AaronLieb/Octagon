import React, { useLayoutEffect, useRef } from 'react';

/** Font steps a tag tries, largest first: the CSS sizes for data-fit 0, 1 and 2. */
const STEPS = 3;

/**
 * A tag at full size when it fits its space, a step or two smaller when it
 * doesn't, and cut off with an ellipsis when even the smallest is too wide.
 */
export function FitTag({ name }: { name: string }) {
  const ref = useRef<HTMLSpanElement>(null);

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    // Set on the element, not through state: fitting changes no layout but its own.
    const fit = () => {
      for (let step = 0; step < STEPS; step++) {
        el.dataset.fit = String(step);
        if (el.scrollWidth <= el.clientWidth) return;
      }
    };
    fit();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(fit);
    observer.observe(el);
    return () => observer.disconnect();
  }, [name]);

  return <span ref={ref} className="bk-tag" title={name || undefined}>{name}</span>;
}
