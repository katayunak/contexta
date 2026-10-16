import { Link } from 'react-router';
import type { ContextGraph, GraphItem } from '../../api/types';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { PlatformBadges } from '../../components/items/Platforms';
import { ApprovalStatusBadge } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { plural } from '../../lib/labels';
import styles from './GraphList.module.css';

interface GraphListProps {
  graph: ContextGraph;
  /** The items that pass the filters, approved and ghosts. */
  items: GraphItem[];
}

/** The graph as a nested list: main context, its sections, their items. */
export function GraphList({ graph, items }: GraphListProps) {
  const { product } = useShell();
  const c = graph.center;
  const bySection = (id: string) => items.filter((it) => it.section === id);

  return (
    <div className={styles.list}>
      <h2 className={styles.center}>
        <Link to={`/p/${product.id}/overview`}>Main context</Link>
        <span className={styles.meta}>
          Revision {c.revision} · {plural(c.itemCount, 'approved item', 'approved items')} · {c.health.headline}
        </span>
      </h2>
      <ul className={styles.sections}>
        {graph.sections.map((s) => {
          const sectionItems = bySection(s.id);
          return (
            <li key={s.id} className={styles.section}>
              <h3 className={styles.sectionTitle}>
                {s.title}
                {s.missing ? (
                  <Badge tone="warn">Missing</Badge>
                ) : (
                  <span className={styles.count}>
                    {s.capabilities ? plural(s.capabilities.length, 'capability', 'capabilities') : plural(s.itemIds.length, 'item', 'items')}
                  </span>
                )}
              </h3>
              {s.capabilities && s.capabilities.length > 0 && (
                <ul className={styles.items}>
                  {s.capabilities.map((cap) => (
                    <li key={cap.id}>
                      {cap.name}: {cap.missing ? <span className={styles.missing}>no approved context</span> : cap.itemIds.join(', ')}
                    </li>
                  ))}
                </ul>
              )}
              {sectionItems.length > 0 && (
                <ul className={styles.items}>
                  {sectionItems.map((it) => (
                    <li key={it.id} data-ghost={it.ghost || undefined}>
                      <Link to={`/p/${product.id}/items/${it.id}`} className={styles.item}>
                        <CategoryIcon category={it.category} size={13} />
                        <span className={styles.itemId}>{it.id}</span>
                        <span>{it.title}</span>
                      </Link>
                      <span className={styles.badges}>
                        {it.ghost && <ApprovalStatusBadge status={it.status} />}
                        <PlatformBadges platforms={it.platforms} />
                      </span>
                    </li>
                  ))}
                </ul>
              )}
              {!s.missing && !s.capabilities && sectionItems.filter((it) => !it.ghost).length === 0 && (
                <p className={styles.hidden}>The filters hide this section's items.</p>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}
