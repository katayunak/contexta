import { useMemo, useRef, type CSSProperties, type KeyboardEvent } from 'react';
import type { Graph } from '../../../api/types';
import { EmptyState } from '../../../components/ui/StateViews';
import { useElementWidth } from '../../../lib/useElementWidth';
import { ContextMap } from './ContextMap';
import { ItemInspector } from './ItemInspector';
import { MapLegend } from './MapLegend';
import { layoutContextMap } from './mapLayout';
import styles from './ContextMapCard.module.css';

interface ContextMapCardProps {
  graph: Graph;
  capabilityOrder: string[];
  selectedId: string | null;
  onSelect: (id: string) => void;
  onClose: () => void;
}

export function ContextMapCard({ graph, capabilityOrder, selectedId, onSelect, onClose }: ContextMapCardProps) {
  const bodyRef = useRef<HTMLDivElement>(null);
  // The layout uses the full card width, so opening the inspector never moves
  // nodes; the map scrolls horizontally instead.
  const width = useElementWidth(bodyRef);
  const { nodes, edges } = graph;
  const layout = useMemo(
    () => (width > 0 ? layoutContextMap(nodes, edges, width, capabilityOrder) : null),
    [nodes, edges, width, capabilityOrder],
  );
  const itemsById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const selected = selectedId ? itemsById.get(selectedId) : undefined;

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'Escape' && selected) {
      e.stopPropagation();
      onClose();
    }
  };

  const bodyStyle = layout ? ({ '--map-height': `${layout.height}px` } as CSSProperties) : undefined;

  return (
    <section className={styles.card} aria-labelledby="context-map-title" onKeyDown={onKeyDown}>
      <header className={styles.header}>
        <div>
          <h2 id="context-map-title">Context map</h2>
          <p className={styles.subtitle}>
            {nodes.length} approved items and {edges.length} explicit relationships. Each item sits to the right of the
            items it builds on. Select an item to inspect it.
          </p>
        </div>
        <MapLegend />
      </header>

      <div ref={bodyRef} className={styles.body} style={bodyStyle}>
        <div className={styles.viewport}>
          {nodes.length === 0 ? (
            <EmptyState compact title="No approved context yet" message="Approved items and their relationships appear here." />
          ) : (
            layout && (
              <ContextMap items={nodes} links={edges} layout={layout} selectedId={selected?.id ?? null} onSelect={onSelect} />
            )
          )}
        </div>
        {selected && <ItemInspector item={selected} links={edges} itemsById={itemsById} onSelect={onSelect} onClose={onClose} />}
      </div>
    </section>
  );
}
