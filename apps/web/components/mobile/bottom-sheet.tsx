'use client';

import { useEffect, useRef, useState } from 'react';
import { X } from 'lucide-react';

// Reusable mobile bottom-sheet shell: drag handle, rounded top corners,
// dimmed backdrop, swipe-down (or drag past a threshold) to dismiss.
// Powers the bottom nav's "More" menu now; the plan is for other mobile
// popovers (sort menu, source-toggle, tag/@-mention picker) to adopt this
// same shell as a fast-follow rather than each inventing their own.
export function BottomSheet({
  open,
  onClose,
  title,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title?: string;
  children: React.ReactNode;
}) {
  const [dragY, setDragY] = useState(0);
  const dragging = useRef(false);
  const startY = useRef(0);

  useEffect(() => {
    if (!open) setDragY(0);
  }, [open]);

  useEffect(() => {
    if (!open) return;
    // Prevent the page behind the sheet from scrolling while it's open —
    // a native-feeling detail, not just a desktop-popover convention.
    const prev = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => { document.body.style.overflow = prev; };
  }, [open]);

  if (!open) return null;

  const onTouchStart = (e: React.TouchEvent) => {
    dragging.current = true;
    startY.current = e.touches[0].clientY;
  };
  const onTouchMove = (e: React.TouchEvent) => {
    if (!dragging.current) return;
    const delta = e.touches[0].clientY - startY.current;
    if (delta > 0) setDragY(delta);
  };
  const onTouchEnd = () => {
    dragging.current = false;
    if (dragY > 90) onClose();
    else setDragY(0);
  };

  return (
    <div className="fixed inset-0 z-modal">
      <div className="absolute inset-0 bg-brand-deep/50 backdrop-blur-sm" onClick={onClose} />
      <div
        className="absolute bottom-0 left-0 right-0 max-h-[80vh] flex flex-col rounded-t-3xl bg-surface shadow-2xl pb-[env(safe-area-inset-bottom)] transition-transform"
        style={{ transform: `translateY(${dragY}px)`, transitionDuration: dragging.current ? '0ms' : '200ms' }}
        onTouchStart={onTouchStart}
        onTouchMove={onTouchMove}
        onTouchEnd={onTouchEnd}
      >
        <div className="flex justify-center pt-2.5 pb-1.5" aria-hidden>
          <span className="h-1 w-9 rounded-full bg-surface-subtle" />
        </div>
        {title && (
          <div className="flex items-center justify-between px-5 pb-2">
            <h2 className="text-sm font-bold text-primary">{title}</h2>
            <button onClick={onClose} aria-label="Close" className="h-7 w-7 flex items-center justify-center rounded-full text-secondary hover:bg-surface-subtle transition">
              <X size={15} />
            </button>
          </div>
        )}
        <div className="overflow-y-auto px-2 pb-4">{children}</div>
      </div>
    </div>
  );
}
export default BottomSheet;
