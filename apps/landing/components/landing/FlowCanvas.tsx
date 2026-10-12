'use client';

import React, { useEffect, useState, useCallback } from 'react';

interface FlowCanvasProps {
  id?: string;
  className?: string;
  containerRef: React.RefObject<HTMLElement | null>;
  pairs: [string, string][];
}

export const FlowCanvas: React.FC<FlowCanvasProps> = ({
  id,
  className = 'canvas-links',
  containerRef,
  pairs,
}) => {
  const [paths, setPaths] = useState<string[]>([]);
  const [viewBox, setViewBox] = useState<string>('0 0 0 0');

  const updatePaths = useCallback(() => {
    const container = containerRef.current;
    if (!container || container.offsetParent === null) return;

    const cRect = container.getBoundingClientRect();
    setViewBox(`0 0 ${container.clientWidth} ${container.clientHeight}`);

    const newPaths = pairs
      .map(([fromId, toId]) => {
        const a = document.getElementById(fromId)?.getBoundingClientRect();
        const b = document.getElementById(toId)?.getBoundingClientRect();
        if (!a || !b) return '';

        if (b.left >= a.right - 20) {
          // forward: right edge -> left edge
          const x1 = a.right - cRect.left;
          const y1 = a.top + a.height / 2 - cRect.top;
          const x2 = b.left - cRect.left;
          const y2 = b.top + b.height / 2 - cRect.top;
          const mx = (x1 + x2) / 2;
          return `M ${x1} ${y1} C ${mx} ${y1}, ${mx} ${y2}, ${x2} ${y2}`;
        }

        // downward: bottom edge -> top edge
        const x1 = a.left + a.width / 2 - cRect.left;
        const y1 = a.bottom - cRect.top;
        const x2 = b.left + b.width / 2 - cRect.left;
        const y2 = b.top - cRect.top;
        const my = (y1 + y2) / 2;
        return `M ${x1} ${y1} C ${x1} ${my}, ${x2} ${my}, ${x2} ${y2}`;
      })
      .filter(Boolean);

    setPaths(newPaths);
  }, [containerRef, pairs]);

  useEffect(() => {
    updatePaths();
    window.addEventListener('resize', updatePaths);
    if (document.fonts && document.fonts.ready) {
      document.fonts.ready.then(updatePaths);
    }
    const timeout = setTimeout(updatePaths, 60);

    return () => {
      window.removeEventListener('resize', updatePaths);
      clearTimeout(timeout);
    };
  }, [updatePaths]);

  return (
    <svg id={id} className={className} viewBox={viewBox} aria-hidden="true">
      {paths.map((d, index) => (
        <path key={index} d={d} />
      ))}
    </svg>
  );
};
