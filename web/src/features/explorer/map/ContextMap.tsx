import { Archive, CircleQuestionMark, GitPullRequestDraft, Lightbulb, TriangleAlert } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import type { ItemSummary, LinkView as Link } from '../../../api/types';
import { CategoryIcon } from '../../../components/items/CategoryIcon';
import { describeItemStatus } from '../../../components/items/StatusBadges';
import { categoryLabel } from '../../../lib/labels';
import { scrollBehavior } from '../../../lib/motion';
import { neighbourhood, type MapLayout } from './mapLayout';
import styles from './ContextMap.module.css';

interface ContextMapProps {
  items: ItemSummary[];
  links: Link[];
  layout: MapLayout;
  selectedId: string | null;
  onSelect: (id: string) => void;
}

export function ContextMap({ items, links, layout, selectedId, onSelect }: ContextMapProps) {
  const [hoverId, setHoverId] = useState<string | null>(null);
  const nodeRefs = useRef(new Map<string, HTMLButtonElement>());
  const focusId = hoverId ?? selectedId;
  const related = useMemo(() => (focusId ? neighbourhood(focusId, links) : null), [focusId, links]);
  const { nodeWidth, nodeHeight } = layout.geometry;

  // Bring the selected node into view, e.g. after choosing it from search.
  useEffect(() => {
    if (selectedId) {
      nodeRefs.current.get(selectedId)?.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: scrollBehavior() });
    }
  }, [selectedId]);

  // Draw highlighted edges last so they sit on top.
  const edges = [...layout.edges].sort((a, b) => Number(isActive(a.link)) - Number(isActive(b.link)));
  function isActive(l: Link) {
    return focusId !== null && (l.from === focusId || l.to === focusId);
  }

  return (
    <div className={styles.canvas} style={{ width: layout.width, height: layout.height }}>
      <svg className={styles.edges} width={layout.width} height={layout.height} aria-hidden="true">
        {edges.map(({ key, link, path }) => (
          <path
            key={key}
            d={path}
            className={styles.edge}
            data-type={link.type}
            data-stale={link.stale || undefined}
            data-active={isActive(link) || undefined}
            data-dimmed={(focusId !== null && !isActive(link)) || undefined}
          />
        ))}
      </svg>

      {items.map((item) => {
        const p = layout.nodes.get(item.id);
        if (!p) return null;
        const selected = item.id === selectedId;
        return (
          <button
            key={item.id}
            ref={(el) => {
              if (el) nodeRefs.current.set(item.id, el);
              else nodeRefs.current.delete(item.id);
            }}
            type="button"
            className={styles.node}
            style={{ left: p.x, top: p.y, width: nodeWidth, height: nodeHeight }}
            data-selected={selected || undefined}
            data-dimmed={(related !== null && !related.has(item.id)) || undefined}
            data-deprecated={item.lifecycle === 'deprecated' || undefined}
            data-stale={item.staleLinkCount > 0 || undefined}
            aria-pressed={selected}
            aria-label={`${item.id}, ${item.title}. ${categoryLabel[item.category]}. ${describeItemStatus(item)}.`}
            onClick={() => onSelect(item.id)}
            onMouseEnter={() => setHoverId(item.id)}
            onMouseLeave={() => setHoverId(null)}
            onFocus={() => setHoverId(item.id)}
            onBlur={() => setHoverId(null)}
          >
            <span className={styles.nodeHead}>
              <CategoryIcon category={item.category} size={13} />
              <span className={styles.nodeId}>{item.id}</span>
              <NodeMarkers item={item} />
            </span>
            <span className={styles.nodeTitle}>{item.title}</span>
          </button>
        );
      })}
    </div>
  );
}

/** Small icons for an item's stale links, revision in progress, certainty and lifecycle. */
export function NodeMarkers({ item }: { item: ItemSummary }) {
  return (
    <span className={styles.markers} aria-hidden="true">
      {item.staleLinkCount > 0 && (
        <span className={styles.marker} data-kind="stale" title="Has a stale dependency">
          <TriangleAlert size={12} strokeWidth={2.4} />
        </span>
      )}
      {item.pendingRevisionId && (
        <span className={styles.marker} data-kind="proposal" title="Revision in progress">
          <GitPullRequestDraft size={12} strokeWidth={2.4} />
        </span>
      )}
      {item.epistemic === 'unresolved' && (
        <span className={styles.marker} data-kind="unresolved" title="Unresolved question">
          <CircleQuestionMark size={12} strokeWidth={2.4} />
        </span>
      )}
      {item.epistemic === 'assumption' && (
        <span className={styles.marker} data-kind="assumption" title="Rests on an assumption">
          <Lightbulb size={12} strokeWidth={2.4} />
        </span>
      )}
      {item.lifecycle === 'deprecated' && (
        <span className={styles.marker} data-kind="deprecated" title="Deprecated">
          <Archive size={12} strokeWidth={2.4} />
        </span>
      )}
    </span>
  );
}
