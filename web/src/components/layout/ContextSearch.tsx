import { Search } from 'lucide-react';
import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react';
import { useNavigate } from 'react-router';
import type { ItemList, ItemSummary } from '../../api/types';
import { useApi } from '../../api/useApi';
import { categoryLabel, contributionStatusLabel } from '../../lib/labels';
import { CategoryIcon } from '../items/CategoryIcon';
import { useShell } from './shellContext';
import styles from './ContextSearch.module.css';

const RESULT_LIMIT = 8;

/** Searches the current product's context items and opens the chosen one. */
export function ContextSearch() {
  const { product } = useShell();
  const navigate = useNavigate();
  const listId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState('');
  const [debounced, setDebounced] = useState('');
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);

  useEffect(() => {
    const timer = setTimeout(() => setDebounced(query.trim()), 150);
    return () => clearTimeout(timer);
  }, [query]);

  useEffect(() => setActive(0), [debounced]);

  // "/" or Cmd/Ctrl+K focuses search from anywhere outside a text field.
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const typing = target?.closest('input, textarea, select, [contenteditable="true"]');
      if ((e.key === 'k' && (e.metaKey || e.ctrlKey)) || (e.key === '/' && !typing)) {
        e.preventDefault();
        inputRef.current?.focus();
        setOpen(true);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  const path = debounced
    ? `/api/products/${product.id}/items?q=${encodeURIComponent(debounced)}&limit=${RESULT_LIMIT}`
    : null;
  const { data, error, loading } = useApi<ItemList>(path);
  const results = data?.items ?? [];
  const settling = loading || debounced !== query.trim();
  const showPanel = open && query.trim().length > 0;
  const activeResult = showPanel ? results[active] : undefined;

  const choose = (item: ItemSummary) => {
    navigate(`/p/${product.id}/items/${encodeURIComponent(item.id)}`);
    setOpen(false);
    setQuery('');
    inputRef.current?.blur();
  };

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        setOpen(true);
        setActive((i) => Math.min(i + 1, Math.max(results.length - 1, 0)));
        break;
      case 'ArrowUp':
        e.preventDefault();
        setActive((i) => Math.max(i - 1, 0));
        break;
      case 'Enter':
        if (activeResult) {
          e.preventDefault();
          choose(activeResult);
        }
        break;
      case 'Escape':
        if (open && query) setOpen(false);
        else setQuery('');
        break;
    }
  };

  return (
    <div className={styles.search}>
      <div className={styles.field}>
        <Search size={15} className={styles.icon} aria-hidden="true" />
        <input
          ref={inputRef}
          className={styles.input}
          type="search"
          role="combobox"
          aria-label="Search context items"
          aria-expanded={showPanel}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={activeResult ? `${listId}-${activeResult.id}` : undefined}
          placeholder="Search context, e.g. timeout or BR-002"
          autoComplete="off"
          spellCheck={false}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setOpen(true);
          }}
          onFocus={() => setOpen(true)}
          onBlur={() => setOpen(false)}
          onKeyDown={onKeyDown}
        />
        <kbd className={styles.kbd} aria-hidden="true">
          /
        </kbd>
      </div>

      {showPanel && (
        <div className={styles.panel}>
          <ul id={listId} role="listbox" aria-label="Matching context items" className={styles.list}>
            {results.map((item, i) => (
              <li
                key={item.id}
                id={`${listId}-${item.id}`}
                role="option"
                aria-selected={i === active}
                className={styles.option}
                onMouseDown={(e) => e.preventDefault()}
                onMouseEnter={() => setActive(i)}
                onClick={() => choose(item)}
              >
                <span className={styles.optionIcon}>
                  <CategoryIcon category={item.category} />
                </span>
                <span className={styles.optionText}>
                  <span className={styles.optionTitle}>
                    <span className={styles.optionId}>{item.id}</span>
                    {item.title}
                  </span>
                  <span className={styles.optionMeta}>
                    {categoryLabel[item.category]} · {item.owner.name}
                    {item.status !== 'approved' && ` · ${contributionStatusLabel[item.status]}`}
                  </span>
                </span>
              </li>
            ))}
          </ul>
          <p className={styles.status} role="status">
            {error
              ? error.message
              : settling && results.length === 0
                ? 'Searching…'
                : results.length === 0
                  ? `No context items match “${query.trim()}”.`
                  : data && data.total > results.length
                    ? `Showing ${results.length} of ${data.total} matches`
                    : `${results.length} ${results.length === 1 ? 'match' : 'matches'}`}
          </p>
        </div>
      )}
    </div>
  );
}
