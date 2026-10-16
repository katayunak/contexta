import { List, Network } from 'lucide-react';
import { useMemo, useState, type KeyboardEvent, type ReactNode } from 'react';
import { useSearchParams } from 'react-router';
import type { ContextGraph, GraphItem, SectionId } from '../../api/types';
import { useApi } from '../../api/useApi';
import { WHOLE_PRODUCT } from '../../components/items/CapabilityOptions';
import { useShell } from '../../components/layout/shellContext';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Select } from '../../components/ui/Field';
import { PageHeader } from '../../components/ui/PageHeader';
import { ErrorState, LoadingState } from '../../components/ui/StateViews';
import { platformSections, plural } from '../../lib/labels';
import { MapLegend } from '../explorer/map/MapLegend';
import { GraphCanvas } from './GraphCanvas';
import { GraphCenterPanel, GraphItemPanel, GraphSectionPanel } from './GraphInspector';
import { GraphList } from './GraphList';
import { filtersActive, itemMatches, type GraphFilters, type GraphSelection } from './graphModel';
import { radialLayout } from './radialLayout';
import styles from './ContextGraphPage.module.css';

const NARROW = '(max-width: 760px)';

/**
 * The main context as a graph: the main context at the center, its sections
 * around it and the approved items that build each section. Proposed items
 * can be shown as faded ghosts; they never count toward the main context.
 */
export function ContextGraphPage() {
  const { product } = useShell();
  const [params, setParams] = useSearchParams();
  const [narrow] = useState(() => window.matchMedia(NARROW).matches);
  const view = params.get('view') === 'list' || (params.get('view') !== 'graph' && narrow) ? 'list' : 'graph';
  const drafts = params.get('drafts') === 'on';
  const platform = params.get('platform') ?? '';
  const capability = params.get('capability') ?? '';
  const relations = params.get('relations') !== 'off';
  const filters: GraphFilters = { platform, capability };
  const selection = selectionFrom(params);

  const result = useApi<ContextGraph>(`/api/products/${product.id}/context-graph${drafts ? '?drafts=true' : ''}`);
  const graph = result.data;
  const capabilityOrder = useMemo(() => product.capabilities.map((c) => c.id), [product.capabilities]);
  const items = useMemo(
    () => graph?.items.filter((it) => itemMatches(it, { platform, capability })) ?? [],
    [graph, platform, capability],
  );
  const links = useMemo(() => {
    if (!graph || !relations) return [];
    const ids = new Set(items.map((it) => it.id));
    return graph.links.filter((l) => ids.has(l.from) && ids.has(l.to));
  }, [graph, items, relations]);
  // The layout depends only on the items shown, so toggling relationships never moves a node.
  const layout = useMemo(() => (graph ? radialLayout(graph.sections, items, capabilityOrder) : null), [graph, items, capabilityOrder]);

  function update(changes: Record<string, string | null>) {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        for (const [key, value] of Object.entries(changes)) {
          if (value) next.set(key, value);
          else next.delete(key);
        }
        return next;
      },
      { replace: true },
    );
  }
  const select = (s: GraphSelection | null) =>
    update({
      item: s?.kind === 'item' ? s.id : null,
      section: s?.kind === 'section' ? s.id : null,
      summary: s?.kind === 'center' ? '1' : null,
    });

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'Escape' && selection) {
      e.stopPropagation();
      select(null);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Context graph"
        description="How the main context is built: its sections around it and the approved items in each, with their relationships. Select a node to inspect it."
        actions={
          <div className={styles.toggle} role="group" aria-label="View">
            <button type="button" aria-pressed={view === 'graph'} onClick={() => update({ view: narrow ? 'graph' : null })}>
              <Network size={15} aria-hidden="true" /> Graph
            </button>
            <button type="button" aria-pressed={view === 'list'} onClick={() => update({ view: narrow ? null : 'list' })}>
              <List size={15} aria-hidden="true" /> List
            </button>
          </div>
        }
      />

      <section className={styles.filters} aria-label="Filters">
        <FilterSelect label="Platform" value={platform} onChange={(v) => update({ platform: v })}>
          <option value="">All platforms</option>
          {platformSections.map((p) => (
            <option key={p.id} value={p.id}>
              {p.id === 'shared' ? 'Shared (every platform)' : p.label}
            </option>
          ))}
        </FilterSelect>
        <FilterSelect label="Capability" value={capability} onChange={(v) => update({ capability: v })}>
          <option value="">All capabilities</option>
          <option value="_none">{WHOLE_PRODUCT} only</option>
          {product.capabilities.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </FilterSelect>
        <label className={styles.check}>
          <input type="checkbox" checked={relations} onChange={(e) => update({ relations: e.target.checked ? null : 'off' })} />
          Relationships
        </label>
        <label className={styles.check}>
          <input type="checkbox" checked={drafts} onChange={(e) => update({ drafts: e.target.checked ? 'on' : null })} />
          Drafts and pending, faded
        </label>
        <div className={styles.legend}>
          <MapLegend />
        </div>
      </section>

      {result.loading ? (
        <LoadingState label="Laying out the context graph…" />
      ) : result.error ? (
        <ErrorState title="The context graph could not be loaded" message={result.error.message} onRetry={result.reload} />
      ) : (
        graph &&
        layout && (
          <section className={styles.card} aria-labelledby="graph-card-title" onKeyDown={onKeyDown}>
            <header className={styles.cardHeader}>
              <h2 id="graph-card-title" className={styles.cardTitle}>
                Main context, revision {graph.center.revision}
              </h2>
              <p className={styles.summary} role="status">
                {summaryText(graph, items, links.length, filtersActive(filters))}
              </p>
            </header>
            {view === 'list' ? (
              <>
                {narrow && (
                  <div className={styles.narrowNote}>
                    <Button size="sm" icon={Network} onClick={() => update({ view: 'graph' })}>
                      Show graph
                    </Button>
                  </div>
                )}
                <GraphList graph={graph} items={items} />
              </>
            ) : (
              <div className={styles.body}>
                <GraphCanvas
                  graph={graph}
                  items={items}
                  links={links}
                  layout={layout}
                  filtered={filtersActive(filters)}
                  selection={selection}
                  onSelect={select}
                />
                <Inspector graph={graph} items={items} selection={selection} onSelect={select} />
              </div>
            )}
          </section>
        )
      )}
      <p className={styles.footer}>
        Built only from merged, active items, as the main context is. Feature-branch work is not shown.{' '}
        <ButtonLink to={`/p/${product.id}/explorer`} size="sm" variant="ghost">
          Open the Explorer
        </ButtonLink>
      </p>
    </div>
  );
}

function Inspector({
  graph,
  items,
  selection,
  onSelect,
}: {
  graph: ContextGraph;
  items: GraphItem[];
  selection: GraphSelection | null;
  onSelect: (s: GraphSelection | null) => void;
}) {
  const allById = useMemo(() => new Map(graph.items.map((it) => [it.id, it])), [graph.items]);
  const visibleById = useMemo(() => new Map(items.map((it) => [it.id, it])), [items]);
  const close = () => onSelect(null);
  const selectItem = (id: string) => onSelect({ kind: 'item', id });

  if (selection?.kind === 'center') return <GraphCenterPanel graph={graph} onClose={close} />;
  if (selection?.kind === 'section') {
    const section = graph.sections.find((s) => s.id === selection.id);
    if (!section) return null;
    const ghosts = items.filter((it) => it.ghost && it.section === section.id);
    return <GraphSectionPanel section={section} itemsById={visibleById} ghosts={ghosts} onSelect={selectItem} onClose={close} />;
  }
  if (selection?.kind === 'item') {
    const item = allById.get(selection.id);
    if (!item) return null;
    return <GraphItemPanel item={item} links={graph.links} itemsById={allById} onSelect={selectItem} onClose={close} />;
  }
  return null;
}

function selectionFrom(params: URLSearchParams): GraphSelection | null {
  const item = params.get('item');
  if (item) return { kind: 'item', id: item };
  const section = params.get('section');
  if (section) return { kind: 'section', id: section as SectionId };
  return params.get('summary') ? { kind: 'center' } : null;
}

function summaryText(graph: ContextGraph, items: GraphItem[], linkCount: number, filtered: boolean): string {
  const approved = items.filter((it) => !it.ghost).length;
  const ghosts = items.length - approved;
  const parts = [
    filtered
      ? `${approved} of ${plural(graph.center.itemCount, 'approved item', 'approved items')} match the filters`
      : plural(approved, 'approved item', 'approved items'),
    `${plural(graph.sections.length, 'section', 'sections')}`,
    plural(linkCount, 'relationship', 'relationships'),
  ];
  if (ghosts > 0) parts.push(`${plural(ghosts, 'proposed item', 'proposed items')}, faded`);
  return parts.join(' · ');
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
