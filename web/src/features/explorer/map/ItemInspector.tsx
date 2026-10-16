import { ArrowRight, TriangleAlert, X } from 'lucide-react';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import type { ItemSummary, LinkView, RelationType } from '../../../api/types';
import { capabilityName } from '../../../components/items/CapabilityOptions';
import { CategoryIcon } from '../../../components/items/CategoryIcon';
import { ItemBadges, ValidationBadge } from '../../../components/items/StatusBadges';
import { useShell } from '../../../components/layout/shellContext';
import { IconButton } from '../../../components/ui/Button';
import { formatRelative } from '../../../lib/format';
import { categoryLabel, incomingRelationLabel, outgoingRelationLabel } from '../../../lib/labels';
import styles from './ItemInspector.module.css';

interface ItemInspectorProps {
  item: ItemSummary;
  links: LinkView[];
  itemsById: Map<string, ItemSummary>;
  onSelect: (id: string) => void;
  onClose: () => void;
  /** Extra details shown before the relationships. */
  children?: ReactNode;
}

const relationOrder: RelationType[] = ['depends_on', 'implements', 'validates'];

/** A compact view of the selected map item, with its relationships. */
export function ItemInspector({ item, links, itemsById, onSelect, onClose, children }: ItemInspectorProps) {
  const { product } = useShell();
  const outgoing = links.filter((l) => l.from === item.id);
  const incoming = links.filter((l) => l.to === item.id);

  return (
    <aside className={styles.inspector} aria-labelledby="inspector-title">
      <div className={styles.top}>
        <span className={styles.type}>
          <CategoryIcon category={item.category} />
          {categoryLabel[item.category]}
        </span>
        <IconButton icon={X} label="Close item details" onClick={onClose} />
      </div>

      <div>
        <p className={styles.id}>
          {item.id}
          {item.version > 0 && ` · v${item.version}`}
        </p>
        <h3 id="inspector-title" className={styles.title}>
          {item.title}
        </h3>
        <p className={styles.summary}>{item.summary}</p>
      </div>

      <div className={styles.badges}>
        <ItemBadges item={item} />
        {item.validation.state !== 'not_applicable' && <ValidationBadge state={item.validation.state} />}
      </div>

      <dl className={styles.facts}>
        <dt>Owner</dt>
        <dd>
          {item.owner.name}
          <span className={styles.muted}>{item.owner.roleName}</span>
        </dd>
        <dt>Capability</dt>
        <dd>{capabilityName(product, item.capability)}</dd>
        {item.approved && (
          <>
            <dt>Approved</dt>
            <dd>
              {item.approved.by.name}, {formatRelative(item.approved.at)}
            </dd>
          </>
        )}
      </dl>

      <Link to={`/p/${product.id}/items/${item.id}`} className={styles.open}>
        Open full details <ArrowRight size={14} aria-hidden="true" />
      </Link>

      {children}

      <section aria-labelledby="inspector-relations">
        <h4 id="inspector-relations" className={styles.sectionTitle}>
          Relationships
        </h4>
        {outgoing.length === 0 && incoming.length === 0 ? (
          <p className={styles.muted}>No explicit relationships yet.</p>
        ) : (
          <div className={styles.groups}>
            {relationOrder.map((type) => (
              <RelationGroup
                key={`out-${type}`}
                label={outgoingRelationLabel[type]}
                links={outgoing.filter((l) => l.type === type)}
                direction="outgoing"
                itemsById={itemsById}
                onSelect={onSelect}
              />
            ))}
            {relationOrder.map((type) => (
              <RelationGroup
                key={`in-${type}`}
                label={incomingRelationLabel[type]}
                links={incoming.filter((l) => l.type === type)}
                direction="incoming"
                itemsById={itemsById}
                onSelect={onSelect}
              />
            ))}
          </div>
        )}
      </section>
    </aside>
  );
}

interface RelationGroupProps {
  label: string;
  links: LinkView[];
  direction: 'outgoing' | 'incoming';
  itemsById: Map<string, ItemSummary>;
  onSelect: (id: string) => void;
}

function RelationGroup({ label, links, direction, itemsById, onSelect }: RelationGroupProps) {
  if (links.length === 0) return null;
  return (
    <div>
      <p className={styles.groupLabel}>
        {label} <span className={styles.count}>{links.length}</span>
      </p>
      <ul className={styles.relations}>
        {links.map((link) => {
          const otherId = direction === 'outgoing' ? link.to : link.from;
          const other = itemsById.get(otherId);
          return (
            <li key={`${link.from}-${link.type}-${link.to}`}>
              <button type="button" className={styles.relation} data-stale={link.stale || undefined} onClick={() => onSelect(otherId)}>
                <span className={styles.relationHead}>
                  {other && <CategoryIcon category={other.category} size={13} />}
                  <span className={styles.relationId}>{otherId}</span>
                  <span className={styles.relationTitle}>{other?.title ?? 'Unknown item'}</span>
                </span>
                {link.stale && (
                  <span className={styles.staleNote}>
                    <TriangleAlert size={12} aria-hidden="true" />
                    {direction === 'outgoing'
                      ? `Checked against v${link.pinnedVersion}; ${otherId} is now v${link.currentVersion}`
                      : `${otherId} last checked v${link.pinnedVersion}; this item is now v${link.currentVersion}`}
                  </span>
                )}
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
