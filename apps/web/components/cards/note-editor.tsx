'use client';

import { useEffect, useRef, useState } from 'react';
import { useCreateBlockNote } from '@blocknote/react';
import { BlockNoteView } from '@blocknote/mantine';
import type { PartialBlock } from '@blocknote/core';
import '@blocknote/mantine/style.css';
import { Loader2 } from 'lucide-react';
import { useTheme } from '@/components/providers/theme-provider';

// Ink/paper tokens (tailwind.config.ts) mapped to BlockNote's own theme
// shape, so the editor reads as part of the app rather than a bolted-on
// widget. There is no CSS-variable passthrough in BlockNote's Theme type —
// these are the same hex values Tailwind resolves ink-*/paper-* to.
export const lightTheme = {
  colors: {
    editor: { text: '#000000', background: '#FFFFFF' },
    menu: { text: '#000000', background: '#FFFFFF' },
    tooltip: { text: '#000000', background: '#EFEFEF' },
    hovered: { text: '#000000', background: '#EFEFEF' },
    selected: { text: '#FFFFFF', background: '#000000' },
    disabled: { text: '#B5B5B5', background: '#EFEFEF' },
    shadow: '#DEDEDE',
    border: '#DEDEDE',
    sideMenu: '#6F6F6F',
  },
  borderRadius: 8,
  fontFamily: 'inherit',
};

export const darkTheme = {
  colors: {
    editor: { text: '#FFFFFF', background: '#111111' },
    menu: { text: '#FFFFFF', background: '#111111' },
    tooltip: { text: '#FFFFFF', background: '#3D3D3D' },
    hovered: { text: '#FFFFFF', background: '#3D3D3D' },
    selected: { text: '#000000', background: '#FFFFFF' },
    disabled: { text: '#6F6F6F', background: '#3D3D3D' },
    shadow: '#000000',
    border: '#3D3D3D',
    sideMenu: '#B5B5B5',
  },
  borderRadius: 8,
  fontFamily: 'inherit',
};

const AUTOSAVE_DELAY_MS = 1500;

// NoteEditor is the block-based note surface — the Reader tab's editable
// counterpart for markdown/text-sourced documents (contentEditable on the
// backend). It loads any previously-saved block JSON, falling back to
// parsing the plain-text extraction into blocks the very first time a
// legacy note is opened, then autosaves both forms on every change.
export function NoteEditor({ docId }: { docId: string }) {
  const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');
  const [initialBlocks, setInitialBlocks] = useState<PartialBlock[] | undefined>(undefined);
  const [initialPlainText, setInitialPlainText] = useState('');

  useEffect(() => {
    let cancelled = false;
    fetch(`/api/documents/${docId}/content`)
      .then((r) => r.json())
      .then((d) => {
        if (cancelled) return;
        if (d.success === false) {
          setState('error');
          return;
        }
        const blocks = d.data?.content_json;
        setInitialBlocks(Array.isArray(blocks) && blocks.length > 0 ? blocks : undefined);
        setInitialPlainText(d.data?.plain_text || '');
        setState('ready');
      })
      .catch(() => {
        if (!cancelled) setState('error');
      });
    return () => {
      cancelled = true;
    };
  }, [docId]);

  if (state === 'loading') {
    return (
      <div className="py-16 flex flex-col items-center gap-3 text-ink-500">
        <Loader2 size={24} className="animate-spin" />
        <p className="text-sm">Loading your note…</p>
      </div>
    );
  }

  if (state === 'error') {
    return (
      <div className="py-16 flex flex-col items-center gap-2 text-center text-ink-500">
        <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">Could not load this note</p>
      </div>
    );
  }

  return <NoteEditorReady docId={docId} initialBlocks={initialBlocks} initialPlainText={initialPlainText} />;
}

// Split out so useCreateBlockNote only ever runs once the initial content
// (fetched async by the parent) is already known — BlockNote has no
// "update initialContent later" API.
function NoteEditorReady({
  docId,
  initialBlocks,
  initialPlainText,
}: {
  docId: string;
  initialBlocks?: PartialBlock[];
  initialPlainText: string;
}) {
  const { theme } = useTheme();
  const editor = useCreateBlockNote({ initialContent: initialBlocks });
  const [status, setStatus] = useState<'idle' | 'saving' | 'saved'>('idle');
  const saveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const parsedFallback = useRef(false);

  useEffect(() => {
    if (initialBlocks || parsedFallback.current || !initialPlainText.trim()) return;
    parsedFallback.current = true;
    const blocks = editor.tryParseMarkdownToBlocks(initialPlainText);
    if (blocks.length > 0) editor.replaceBlocks(editor.document, blocks);
    // Runs at most once — the first time a pre-existing plain-text note is
    // opened in the block editor. Every save after that persists content_json
    // directly, so this fallback never fires again for the same note.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const save = () => {
      setStatus('saving');
      const plainText = editor.blocksToMarkdownLossy(editor.document);
      fetch(`/api/documents/${docId}/content`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ plain_text: plainText, content_json: editor.document }),
      })
        .then(() => setStatus('saved'))
        .catch(() => setStatus('idle'));
    };

    const unsubscribe = editor.onChange(() => {
      setStatus('idle');
      if (saveTimer.current) clearTimeout(saveTimer.current);
      saveTimer.current = setTimeout(save, AUTOSAVE_DELAY_MS);
    });
    return () => {
      unsubscribe();
      if (saveTimer.current) clearTimeout(saveTimer.current);
    };
  }, [editor, docId]);

  return (
    <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 overflow-hidden">
      <div className="flex items-center justify-end px-4 py-2 border-b border-ink-075 dark:border-ink-700 text-[11px] font-semibold text-ink-500 h-8">
        {status === 'saving' ? 'Saving…' : status === 'saved' ? 'Saved' : ''}
      </div>
      <div className="p-2">
        <BlockNoteView editor={editor} theme={theme === 'dark' ? darkTheme : lightTheme} />
      </div>
    </div>
  );
}

export default NoteEditor;
