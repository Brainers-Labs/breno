'use client';

import { useEffect, useRef, useState } from 'react';
import { useCreateBlockNote } from '@blocknote/react';
import { BlockNoteView } from '@blocknote/mantine';
import type { BlockNoteEditor, PartialBlock } from '@blocknote/core';
import '@blocknote/mantine/style.css';
import { AlertCircle, ArrowUp, Check, Copy, Heading1, Heading2, List, ListOrdered, ListTodo, Loader2, Save, Sparkles, X } from 'lucide-react';
import { useTheme } from '@/components/providers/theme-provider';

// Quick-insert buttons for the common blocks — BlockNote's own formatting
// lives behind the "/" slash-command menu or a selection toolbar, neither of
// which is discoverable at a glance. These insert directly at the cursor so
// headings/lists/checklists don't require knowing the slash commands exist.
const QUICK_BLOCKS: { label: string; icon: typeof Heading1; block: PartialBlock }[] = [
  { label: 'Heading 1', icon: Heading1, block: { type: 'heading', props: { level: 1 }, content: '' } as PartialBlock },
  { label: 'Heading 2', icon: Heading2, block: { type: 'heading', props: { level: 2 }, content: '' } as PartialBlock },
  { label: 'Bulleted list', icon: List, block: { type: 'bulletListItem', content: '' } as PartialBlock },
  { label: 'Numbered list', icon: ListOrdered, block: { type: 'numberedListItem', content: '' } as PartialBlock },
  { label: 'Checklist', icon: ListTodo, block: { type: 'checkListItem', content: '' } as PartialBlock },
];

function insertQuickBlock(editor: BlockNoteEditor, block: PartialBlock) {
  const cursor = editor.getTextCursorPosition();
  const [inserted] = editor.insertBlocks([block], cursor.block, 'after');
  editor.setTextCursorPosition(inserted.id, 'end');
  editor.focus();
}

// Inserts a whole Markdown-parsed batch (headings, lists, checklists — real
// blocks, not one flat paragraph) at the cursor, same anchor logic as
// insertQuickBlock but for an arbitrary number of generated blocks at once.
function insertGeneratedBlocks(editor: BlockNoteEditor, blocks: PartialBlock[]) {
  if (blocks.length === 0) return;
  const cursor = editor.getTextCursorPosition();
  const inserted = editor.insertBlocks(blocks, cursor.block, 'after');
  const last = inserted[inserted.length - 1];
  if (last) editor.setTextCursorPosition(last.id, 'end');
  editor.focus();
}

// Ink/paper tokens (tailwind.config.ts) mapped to BlockNote's own theme
// shape, so the editor reads as part of the app rather than a bolted-on
// widget. There is no CSS-variable passthrough in BlockNote's Theme type —
// these are the same hex values Tailwind resolves ink-*/paper-* to.
export const lightTheme = {
  colors: {
    editor: { text: '#161B19', background: '#FFFFFF' },
    menu: { text: '#161B19', background: '#FFFFFF' },
    tooltip: { text: '#161B19', background: '#E8EFEB' },
    hovered: { text: '#161B19', background: '#E8EFEB' },
    selected: { text: '#FFFFFF', background: '#176B5B' },
    disabled: { text: '#9BA8A3', background: '#E8EFEB' },
    shadow: '#E5EBE7',
    border: '#E5EBE7',
    sideMenu: '#4D5753',
  },
  borderRadius: 8,
  fontFamily: 'inherit',
};

export const darkTheme = {
  colors: {
    editor: { text: '#F7F8F4', background: '#0D2924' },
    menu: { text: '#F7F8F4', background: '#0D2924' },
    tooltip: { text: '#F7F8F4', background: '#112F29' },
    hovered: { text: '#F7F8F4', background: '#112F29' },
    selected: { text: '#FFFFFF', background: '#176B5B' },
    disabled: { text: '#7C8581', background: '#112F29' },
    shadow: 'rgba(7, 20, 18, 0.50)',
    border: 'rgba(205, 237, 224, 0.10)',
    sideMenu: '#CDEDE0',
  },
  borderRadius: 8,
  fontFamily: 'inherit',
};

const AUTOSAVE_DELAY_MS = 1500;

// NoteEditor is the Notebook tab's editable content surface for
// markdown/text-sourced documents (contentEditable on the backend). It loads
// any previously-saved block JSON, falling back to parsing the plain-text
// extraction into blocks the very first time a legacy note is opened, then
// autosaves both forms on every change.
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
  const [status, setStatus] = useState<'idle' | 'saving' | 'saved' | 'error'>('idle');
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

  // A plain function (not useCallback) is fine here: it's only ever invoked
  // from the debounce timer below or the manual Save/Retry button, never
  // passed as a dependency anywhere that would care about identity.
  const save = () => {
    setStatus('saving');
    const plainText = editor.blocksToMarkdownLossy(editor.document);
    fetch(`/api/documents/${docId}/content`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ plain_text: plainText, content_json: editor.document }),
    })
      .then((r) => { if (!r.ok) throw new Error(); setStatus('saved'); })
      // A failed autosave used to silently revert to 'idle' — visually
      // identical to "nothing typed yet," so a real save failure went
      // completely unnoticed. Surface it and let the user force a retry.
      .catch(() => setStatus('error'));
  };

  useEffect(() => {
    const unsubscribe = editor.onChange(() => {
      setStatus('idle');
      if (saveTimer.current) clearTimeout(saveTimer.current);
      saveTimer.current = setTimeout(save, AUTOSAVE_DELAY_MS);
    });
    return () => {
      unsubscribe();
      if (saveTimer.current) clearTimeout(saveTimer.current);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [editor, docId]);

  const [copied, setCopied] = useState(false);
  const copy = () => {
    navigator.clipboard.writeText(editor.blocksToMarkdownLossy(editor.document)).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    });
  };

  // "Write with Breno": a one-line instruction goes to the AI writing
  // assistant scoped to this note (apps/api DocumentHandler.WriteAssist),
  // which drafts Markdown grounded in whatever the note already says. The
  // response is parsed with the editor's own Markdown parser — the same one
  // used for the legacy plain-text fallback above — so headings/lists/
  // checklists land as real blocks instead of one flat paragraph.
  const [writeOpen, setWriteOpen] = useState(false);
  const [writePrompt, setWritePrompt] = useState('');
  const [writeBusy, setWriteBusy] = useState(false);
  const [writeError, setWriteError] = useState('');
  const writeInputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (writeOpen) writeInputRef.current?.focus();
  }, [writeOpen]);

  const submitWrite = async () => {
    const instruction = writePrompt.trim();
    if (!instruction || writeBusy) return;
    setWriteBusy(true);
    setWriteError('');
    try {
      const res = await fetch(`/api/documents/${docId}/write-assist`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ instruction }),
      });
      const data = await res.json();
      if (!res.ok || data.success === false || !data.content) {
        setWriteError(data.error?.message || 'Could not generate that — try again.');
        return;
      }
      const blocks = editor.tryParseMarkdownToBlocks(data.content);
      insertGeneratedBlocks(editor, blocks);
      setWritePrompt('');
      setWriteOpen(false);
    } catch {
      setWriteError('Network error. Please try again.');
    } finally {
      setWriteBusy(false);
    }
  };

  return (
    <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 overflow-hidden">
      <div className="flex items-center justify-between px-4 py-2 border-b border-ink-075 dark:border-ink-700 h-8">
        {status === 'error' ? (
          <button
            onClick={save}
            className="flex items-center gap-1.5 text-[11px] font-semibold text-error hover:underline"
          >
            <AlertCircle size={12} /> Couldn't save — retry
          </button>
        ) : (
          <span className="text-[11px] font-semibold text-ink-500">
            {status === 'saving' ? 'Saving…' : status === 'saved' ? 'Saved' : ''}
          </span>
        )}
        <div className="flex items-center gap-3">
          <button
            onClick={save}
            title="Save now"
            aria-label="Save now"
            className="flex items-center gap-1.5 text-xs font-semibold text-ink-700 dark:text-ink-150 hover:text-ink-1000 dark:hover:text-paper-0 transition"
          >
            <Save size={13} /> Save
          </button>
          <button
            onClick={copy}
            className="flex items-center gap-1.5 text-xs font-semibold text-ink-700 dark:text-ink-150 hover:text-ink-1000 dark:hover:text-paper-0 transition"
          >
            {copied ? <Check size={13} /> : <Copy size={13} />} {copied ? 'Copied' : 'Copy'}
          </button>
        </div>
      </div>
      <div className="flex items-center gap-0.5 px-2 py-1.5 border-b border-ink-075 dark:border-ink-700 overflow-x-auto">
        {QUICK_BLOCKS.map(({ label, icon: Icon, block }) => (
          <button
            key={label}
            onClick={() => insertQuickBlock(editor, block)}
            title={label}
            aria-label={label}
            className="h-7 w-7 flex items-center justify-center rounded-md text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0 transition"
          >
            <Icon size={14} />
          </button>
        ))}
        <span className="mx-1 h-4 w-px bg-ink-150 dark:bg-ink-700" />
        <button
          onClick={() => setWriteOpen((v) => !v)}
          aria-pressed={writeOpen}
          className={`flex items-center gap-1.5 h-7 px-2.5 rounded-md text-xs font-semibold transition ${
            writeOpen
              ? 'bg-violet/10 text-violet'
              : 'text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0'
          }`}
        >
          <Sparkles size={13} /> Write with Breno
        </button>
      </div>

      {writeOpen && (
        <div className="px-3 py-2.5 border-b border-ink-075 dark:border-ink-700 bg-violet/5">
          <div className="flex items-start gap-2">
            <textarea
              ref={writeInputRef}
              value={writePrompt}
              onChange={(e) => setWritePrompt(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.shiftKey) {
                  e.preventDefault();
                  submitWrite();
                } else if (e.key === 'Escape') {
                  setWriteOpen(false);
                }
              }}
              placeholder="Ask Breno to write something — e.g. “outline the key risks as a checklist”"
              rows={1}
              disabled={writeBusy}
              className="flex-1 resize-none bg-transparent text-sm leading-relaxed text-ink-1000 dark:text-paper-0 placeholder:text-ink-500 focus:outline-none disabled:opacity-60"
            />
            <button
              onClick={submitWrite}
              disabled={writeBusy || !writePrompt.trim()}
              aria-label="Generate"
              className="h-7 w-7 shrink-0 flex items-center justify-center rounded-md bg-violet text-white disabled:opacity-40 transition"
            >
              {writeBusy ? <Loader2 size={13} className="animate-spin" /> : <ArrowUp size={13} />}
            </button>
            <button
              onClick={() => { setWriteOpen(false); setWriteError(''); }}
              aria-label="Close"
              className="h-7 w-7 shrink-0 flex items-center justify-center rounded-md text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
            >
              <X size={13} />
            </button>
          </div>
          {writeError && <p className="mt-1.5 text-xs text-error">{writeError}</p>}
        </div>
      )}

      <div className="p-2">
        <BlockNoteView editor={editor} theme={theme === 'dark' ? darkTheme : lightTheme} />
      </div>
    </div>
  );
}

export default NoteEditor;
