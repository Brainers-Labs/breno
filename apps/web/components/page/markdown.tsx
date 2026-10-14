'use client';

import React from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { cn } from '@/lib/utils';

// Markdown rendered with Breno tokens (no typography plugin in this app).
export function Markdown({ children, className }: { children: string; className?: string }) {
  return (
    <div className={cn('space-y-2 text-sm leading-relaxed text-primary', className)}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          h1: (p) => <h3 className="mt-3 text-base font-semibold" {...p} />,
          h2: (p) => <h4 className="mt-3 text-[14px] font-semibold" {...p} />,
          h3: (p) => <h5 className="mt-2 text-sm font-semibold" {...p} />,
          ul: (p) => <ul className="ml-5 list-disc space-y-1" {...p} />,
          ol: (p) => <ol className="ml-5 list-decimal space-y-1" {...p} />,
          a: (p) => <a className="font-medium underline" target="_blank" rel="noreferrer" {...p} />,
          code: (p) => <code className="rounded bg-surface-subtle px-1 py-0.5 font-mono text-xs" {...p} />,
          pre: (p) => <pre className="overflow-x-auto rounded-[10px] bg-surface-subtle p-3 text-xs" {...p} />,
          blockquote: (p) => <blockquote className="border-l-2 border-hairline-strong pl-3 text-secondary" {...p} />,
          table: (p) => <div className="overflow-x-auto"><table className="w-full text-xs" {...p} /></div>,
          th: (p) => <th className="border-b border-hairline px-2 py-1 text-left font-semibold" {...p} />,
          td: (p) => <td className="border-b border-hairline px-2 py-1" {...p} />,
        }}
      >
        {children}
      </ReactMarkdown>
    </div>
  );
}
