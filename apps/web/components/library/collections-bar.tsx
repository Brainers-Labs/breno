'use client';

import { useCallback, useEffect, useState } from 'react';
import { FolderPlus, Loader2, X } from 'lucide-react';

export interface Collection {
  id: string;
  name: string;
  doc_count: number;
}

// Collections (PE audit item 1b) — user-curated folders of library items,
// browsed here and managed (renamed, deleted) here; per-item membership is
// managed from the item detail page, the same split tags already use
// (grid shows them, the item page edits them).
export function CollectionsBar({
  activeId,
  onSelect,
}: {
  activeId: string | null;
  onSelect: (id: string | null) => void;
}) {
  const [collections, setCollections] = useState<Collection[]>([]);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [newName, setNewName] = useState('');

  const load = useCallback(() => {
    fetch('/api/collections')
      .then(r => r.json())
      .then(d => setCollections(Array.isArray(d.data) ? d.data : []))
      .catch(() => setCollections([]))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => { load(); }, [load]);

  const create = async () => {
    const name = newName.trim();
    if (!name) { setCreating(false); return; }
    setNewName('');
    setCreating(false);
    const res = await fetch('/api/collections', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name }),
    });
    if (res.ok) load();
  };

  const remove = async (id: string) => {
    if (activeId === id) onSelect(null);
    setCollections(prev => prev.filter(c => c.id !== id));
    await fetch(`/api/collections/${id}`, { method: 'DELETE' });
  };

  if (loading) {
    return (
      <div className="flex items-center gap-2 text-ink-500">
        <Loader2 size={13} className="animate-spin" />
      </div>
    );
  }

  return (
    <div className="flex items-center gap-2 flex-wrap">
      {collections.map(c => (
        <span
          key={c.id}
          className={`group inline-flex items-center gap-1.5 pl-3 pr-1.5 py-1 rounded-full border text-xs font-semibold transition ${
            activeId === c.id
              ? 'border-ink-1000 dark:border-paper-0 bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000'
              : 'border-ink-150 dark:border-ink-700 text-ink-700 dark:text-ink-150 hover:border-ink-500'
          }`}
        >
          <button onClick={() => onSelect(activeId === c.id ? null : c.id)}>
            {c.name} <span className="opacity-60">{c.doc_count}</span>
          </button>
          <button
            onClick={() => remove(c.id)}
            aria-label={`Delete collection ${c.name}`}
            className="opacity-0 group-hover:opacity-100 transition"
          >
            <X size={12} />
          </button>
        </span>
      ))}

      {creating ? (
        <input
          autoFocus
          value={newName}
          onChange={e => setNewName(e.target.value)}
          onBlur={create}
          onKeyDown={e => {
            if (e.key === 'Enter') create();
            else if (e.key === 'Escape') { setCreating(false); setNewName(''); }
          }}
          placeholder="Collection name"
          className="w-36 px-3 py-1 rounded-full border border-ink-150 dark:border-ink-700 bg-transparent text-xs outline-none text-ink-1000 dark:text-paper-0"
        />
      ) : (
        <button
          onClick={() => setCreating(true)}
          className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full border border-dashed border-ink-150 dark:border-ink-700 text-xs font-semibold text-ink-500 hover:border-ink-500 hover:text-ink-1000 dark:hover:text-paper-0 transition"
        >
          <FolderPlus size={13} /> New collection
        </button>
      )}
    </div>
  );
}
export default CollectionsBar;
