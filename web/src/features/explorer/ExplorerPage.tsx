import { List, Map as MapIcon, Network, Plus, Search, X } from 'lucide-react';
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { Link, useSearchParams } from 'react-router';
import type { Graph, ItemList, ItemSummary } from '../../api/types';
import { useApi, type ApiResult } from '../../api/useApi';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { WHOLE_PRODUCT } from '../../components/items/CapabilityOptions';
import { PlatformBadges } from '../../components/items/Platforms';
import { ItemBadges } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Select, TextInput } from '../../components/ui/Field';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { categories, categoryLabel, platformSections, plural, relationTypes } from '../../lib/labels';
import { ContextMapCard } from './map/ContextMapCard';
import styles from './ExplorerPage.module.css';

/** Status filter values. "approved" is the default: the official product context. */
const statusOptions = [
  { value: 'approved', label: 'Approved (official)' },
  { value: 'active', label: 'All except archived' },
  { value: 'pending_review', label: 'Pending review' },
  { value: 'awaiting_merge', label: 'Approved, awaiting merge' },
  { value: 'draft', label: 'Draft' },
  { value: 'changes_requested', label: 'Changes requested' },
  { value: 'rejected', label: 'Rejected' },
  { value: 'archived', label: 'Archived' },
  { value: 'all', label: 'All statuses' },
];

const filterKeys = ['q', 'capability', 'category', 'platform', 'role', 'status', 'relation', 'relatedTo'] as const;

export function ExplorerPage() {
  const { product, membership } = useShell();
  const [params, setParams] = useSearchParams();
  const view = params.get('view') === 'map' ? 'map' : 'list';
  const status = params.get('status') ?? 'approved';
  const [text, setText] = useState(params.get('q') ?? '');

  // Debounce typing into the URL so every keystroke does not refetch.
  useEffect(() => {
    const timer = setTimeout(() => {
      if ((params.get('q') ?? '') !== text.trim()) update('q', text.trim());
    }, 250);
    return () => clearTimeout(timer);
  }, [text]); // only the typed text should trigger an update

  function update(key: string, value: string) {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (value) next.set(key, value);
        else next.delete(key);
        return next;
      },
      { replace: true },
    );
  }

  const query = new URLSearchParams();
  for (const key of filterKeys) {
    const value = key === 'status' ? (status === 'active' ? '' : status) : params.get(key);
    if (value) query.set(key, value);
  }
  const listPath = `/api/products/${product.id}/items?${query.toString()}`;
  const list = useApi<ItemList>(view === 'list' ? listPath : null);
  const graph = useApi<Graph>(view === 'map' ? `/api/products/${product.id}/graph` : null);
  const activeFilters = filterKeys.filter((k) => k !== 'status' && params.get(k)).length + (status !== 'approved' ? 1 : 0);

  const clearFilters = () => {
    setText('');
    setParams(view === 'map' ? { view: 'map' } : {}, { replace: true });
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Context Explorer"
        description="Browse context by capability, inspect items and follow their relationships. Approved items are the official context; other statuses are shown only when you filter for them."
        actions={
          <>
            <div className={styles.toggle} role="group" aria-label="View">
              <button type="button" aria-pressed={view === 'list'} onClick={() => update('view', '')}>
                <List size={15} aria-hidden="true" /> List
              </button>
              <button type="button" aria-pressed={view === 'map'} onClick={() => update('view', 'map')}>
                <MapIcon size={15} aria-hidden="true" /> Map
              </button>
              <Link to={`/p/${product.id}/graph`}>
                <Network size={15} aria-hidden="true" /> Graph
              </Link>
            </div>
            {membership && (
              <ButtonLink to={`/p/${product.id}/contribute/new`} variant="primary" icon={Plus}>
                Contribute
              </ButtonLink>
            )}
          </>
        }
      />

      {view === 'list' ? (
        <>
          <section className={styles.filters} aria-label="Filters">
            <label className={styles.search}>
              <Search size={15} aria-hidden="true" />
              <span className="visually-hidden">Search items</span>
              <TextInput value={text} onChange={(e) => setText(e.target.value)} placeholder="Search by ID, title, fact or text" type="search" />
            </label>
            <FilterSelect label="Capability" value={params.get('capability') ?? ''} onChange={(v) => update('capability', v)}>
              <option value="">All capabilities</option>
              <option value="_none">{WHOLE_PRODUCT} only</option>
              {product.capabilities.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </FilterSelect>
            <FilterSelect label="Category" value={params.get('category') ?? ''} onChange={(v) => update('category', v)}>
              <option value="">All categories</option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.label}
                </option>
              ))}
            </FilterSelect>
            <FilterSelect label="Platform" value={params.get('platform') ?? ''} onChange={(v) => update('platform', v)}>
              <option value="">All platforms</option>
              {platformSections.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.id === 'shared' ? 'Shared (every platform)' : p.label}
                </option>
              ))}
            </FilterSelect>
            <FilterSelect label="Contributor role" value={params.get('role') ?? ''} onChange={(v) => update('role', v)}>
              <option value="">All roles</option>
              {product.roles.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </FilterSelect>
            <FilterSelect label="Approval status" value={status} onChange={(v) => update('status', v === 'approved' ? '' : v)}>
              {statusOptions.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </FilterSelect>
            <FilterSelect label="Relationship" value={params.get('relation') ?? ''} onChange={(v) => update('relation', v)}>
              <option value="">Any relationship</option>
              {relationTypes.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.label}
                </option>
              ))}
              <option value="stale">Has a stale link</option>
              <option value="none">No relationships</option>
            </FilterSelect>
          </section>
          {params.get('relatedTo') && (
            <p className={styles.related}>
              Showing items directly linked to <strong>{params.get('relatedTo')}</strong>.{' '}
              <button type="button" className={styles.linkButton} onClick={() => update('relatedTo', '')}>
                Show all
              </button>
            </p>
          )}
          <ItemResults result={list} activeFilters={activeFilters} onClear={clearFilters} />
        </>
      ) : (
        <MapView graph={graph} />
      )}
    </div>
  );
}

function FilterSelect({ label, value, onChange, children }: { label: string; value: string; onChange: (v: string) => void; children: ReactNode }) {
  return (
    <label className={styles.filter}>
      <span className={styles.filterLabel}>{label}</span>
      <Select value={value} onChange={(e) => onChange(e.target.value)}>
        {children}
      </Select>
    </label>
  );
}

function ItemResults({ result, activeFilters, onClear }: { result: ApiResult<ItemList>; activeFilters: number; onClear: () => void }) {
  const { product } = useShell();
  const groups = useMemo(() => {
    const items = result.data?.items ?? [];
    const byCap = new Map<string, ItemSummary[]>();
    for (const it of items) byCap.set(it.capability, [...(byCap.get(it.capability) ?? []), it]);
    // Whole-product context (no capability) first, then each capability in product order.
    const ordered: { id: string; name: string; items: ItemSummary[] }[] = [];
    if (byCap.has('')) ordered.push({ id: '_whole', name: WHOLE_PRODUCT, items: byCap.get('')! });
    for (const c of product.capabilities) {
      if (byCap.has(c.id)) ordered.push({ id: c.id, name: c.name, items: byCap.get(c.id)! });
    }
    const known = new Set(['', ...product.capabilities.map((c) => c.id)]);
    const other = items.filter((it) => !known.has(it.capability));
    if (other.length > 0) ordered.push({ id: '_other', name: 'Unknown capability', items: other });
    return ordered;
  }, [result.data, product.capabilities]);

  if (result.loading && !result.data) return <LoadingState label="Searching context…" />;
  if (result.error) return <ErrorState title="Items could not be loaded" message={result.error.message} onRetry={result.reload} />;
  const total = result.data?.total ?? 0;

  return (
    <div className={styles.results}>
      <div className={styles.resultsHead}>
        <p className={styles.count} role="status">
          {plural(total, 'item', 'items')}
          {activeFilters > 0 && ` · ${plural(activeFilters, 'filter', 'filters')} applied`}
        </p>
        {activeFilters > 0 && (
          <Button size="sm" variant="ghost" icon={X} onClick={onClear}>
            Clear filters
          </Button>
        )}
      </div>
      {total === 0 ? (
        <EmptyState compact title="No matching items" message="Change the filters, or contribute the missing context." />
      ) : (
        groups.map((g) => (
          <section key={g.id} className={styles.group} aria-labelledby={`cap-${g.id}`}>
            <h2 id={`cap-${g.id}`} className={styles.groupTitle}>
              {g.name} <span className={styles.groupCount}>{g.items.length}</span>
            </h2>
            <table className={styles.table}>
              <thead>
                <tr>
                  <th scope="col">Item</th>
                  <th scope="col">Category</th>
                  <th scope="col">Owner</th>
                  <th scope="col">Status</th>
                  <th scope="col" className={styles.num}>
                    Links
                  </th>
                </tr>
              </thead>
              <tbody>
                {g.items.map((it) => (
                  <tr key={`${it.id}-${it.contributionId ?? 'official'}`}>
                    <td>
                      <Link to={`/p/${product.id}/items/${it.id}`} className={styles.itemLink}>
                        <span className={styles.itemId}>{it.id}</span>
                        <span className={styles.itemTitle}>{it.title}</span>
                      </Link>
                      <p className={styles.itemSummary}>{it.summary}</p>
                    </td>
                    <td className={styles.category}>
                      <CategoryIcon category={it.category} /> {categoryLabel[it.category]}
                    </td>
                    <td>
                      <span className={styles.owner}>{it.owner.name}</span>
                      <span className={styles.ownerRole}>{it.owner.roleName}</span>
                    </td>
                    <td>
                      <span className={styles.badges}>
                        <ItemBadges item={it} />
                        <PlatformBadges platforms={it.platforms} />
                      </span>
                    </td>
                    <td className={styles.num}>{it.linkCount}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        ))
      )}
    </div>
  );
}

function MapView({ graph }: { graph: ApiResult<Graph> }) {
  const { product } = useShell();
  const [params, setParams] = useSearchParams();
  const selectedId = params.get('item');
  const capabilityOrder = useMemo(() => product.capabilities.map((c) => c.id), [product.capabilities]);
  const select = (id: string | null) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (id) next.set('item', id);
        else next.delete('item');
        return next;
      },
      { replace: true },
    );

  if (graph.loading) return <LoadingState label="Laying out the context map…" />;
  if (graph.error) return <ErrorState title="The map could not be loaded" message={graph.error.message} onRetry={graph.reload} />;
  if (!graph.data) return null;
  return (
    <ContextMapCard
      graph={graph.data}
      capabilityOrder={capabilityOrder}
      selectedId={selectedId}
      onSelect={(id) => select(id)}
      onClose={() => select(null)}
    />
  );
}
