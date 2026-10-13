import React from 'react';
import { ArrowUpRight, Loader2 } from 'lucide-react';

/**
 * The header's call-to-action as a form button: a light pill with a rotating
 * gradient border, and a separate arrow tile set off by a small gap. On hover
 * the tile swaps to the label's left, keeping the same gap.
 */
export function AuthButton({
  children,
  loading,
  className = '',
  ...rest
}: React.ButtonHTMLAttributes<HTMLButtonElement> & { loading?: boolean }) {
  return (
    <button {...rest} className={`auth-btn ${className}`} aria-busy={loading || undefined}>
      <span className="auth-btn__tile auth-btn__tile--lead" aria-hidden="true">
        <ArrowUpRight size={18} />
      </span>
      <span className="auth-btn__label">
        {loading && <Loader2 size={16} className="animate-spin" />}
        {children}
      </span>
      <span className="auth-btn__tile auth-btn__tile--trail" aria-hidden="true">
        <ArrowUpRight size={18} />
      </span>
    </button>
  );
}
