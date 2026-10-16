import { ArrowRight, FileWarning, X } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { apiGetText, toApiError, type ApiError } from '../../api/client';
import type { ContextGraph, GraphItem, GraphLink, GraphSection, ItemDetail } from '../../api/types';
import { useApi } from '../../api/useApi';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { useShell } from '../../components/layout/shellContext';
import { IconButton } from '../../components/ui/Button';
import { Markdown } from '../../components/ui/Markdown';
import { formatDateTime, formatRelative } from '../../lib/format';
import { plural } from '../../lib/labels';
import { ItemInspector } from '../explorer/map/ItemInspector';
import styles from './GraphInspector.module.css';

interface ItemPanelProps {
  item: GraphItem;
  links: GraphLink[];
  itemsById: Map<string, GraphItem>;
  onSelect: (id: string) => void;
  onClose: () => void;
}

/** The selected item: summary, relationships, facts, and its content rendered or as the stored file. */
export function GraphItemPanel({ item, links, itemsById, onSelect, onClose }: ItemPanelProps) {
  return (
    <ItemInspector item={item} links={links} itemsById={itemsById} onSelect={onSelect} onClose={onClose}>
      {item.ghost && (
        <p className={styles.ghostNote}>
          Proposed in {item.contributionId}. It is not part of the main context until it is approved and merged.
        </p>
      )}
      {item.facts.length > 0 && (
        <section aria-labelledby="graph-facts">
          <h4 id="graph-facts" className={styles.heading}>
            Facts
          </h4>
          <ul className={styles.facts}>
            {item.facts.map((f) => (
              <li key={f.key}>
                <code>{f.key}</code> = {f.value}
              </li>
            ))}
          </ul>
        </section>
      )}
      <ItemContent key={item.id} item={item} />
    </ItemInspector>
  );
}

function ItemContent({ item }: { item: GraphItem }) {
  const { product } = useShell();
  const [raw, setRaw] = useState(false);
  const detail = useApi<ItemDetail>(`/api/products/${product.id}/items/${encodeURIComponent(item.id)}`);
  const file = useRawFile(raw && !item.ghost ? `/api/products/${product.id}/items/${encodeURIComponent(item.id)}/file` : null);

  let body: ReactNode;
  if (raw) {
    if (item.ghost || file.error?.status === 404) {
      body = <p className={styles.muted}>No file yet. A proposed item gets its file when it is merged into main.</p>;
    } else if (file.error) {
      body = <p className={styles.error}>{file.error.message}</p>;
    } else if (file.text === undefined) {
      body = <p className={styles.muted}>Loading the file…</p>;
    } else {
      body = (
        <pre className={styles.raw} aria-label={`${item.id}.md as stored`}>
          {file.text}
        </pre>
      );
    }
  } else if (detail.error) {
    body = <p className={styles.error}>{detail.error.message}</p>;
  } else if (!detail.data) {
    body = <p className={styles.muted}>Loading the content…</p>;
  } else {
    body = <Markdown source={detail.data.body} />;
  }

  return (
    <section aria-labelledby="graph-content">
      <div className={styles.contentHead}>
        <h4 id="graph-content" className={styles.heading}>
          Content
        </h4>
        <div className={styles.toggle} role="group" aria-label="Content view">
          <button type="button" aria-pressed={!raw} onClick={() => setRaw(false)}>
            Rendered
          </button>
          <button type="button" aria-pressed={raw} onClick={() => setRaw(true)}>
            Raw file
          </button>
        </div>
      </div>
      <div className={styles.content}>{body}</div>
    </section>
  );
}

/** Fetches a text file; null skips. */
function useRawFile(path: string | null): { text?: string; error?: ApiError } {
  const [state, setState] = useState<{ path: string | null; text?: string; error?: ApiError }>({ path: null });
  useEffect(() => {
    if (path === null) return;
    const controller = new AbortController();
    apiGetText(path, controller.signal).then(
      (text) => setState({ path, text }),
      (err: unknown) => {
        if (!controller.signal.aborted) setState({ path, error: toApiError(err) });
      },
    );
    return () => controller.abort();
  }, [path]);
  return state.path === path ? state : {};
}

interface PanelProps {
  title: string;
  label: string;
  onClose: () => void;
  children: ReactNode;
}

function Panel({ title, label, onClose, children }: PanelProps) {
  return (
    <aside className={styles.panel} aria-labelledby="graph-panel-title">
      <div className={styles.top}>
        <span className={styles.kind}>{label}</span>
        <IconButton icon={X} label="Close details" onClick={onClose} />
      </div>
      <h3 id="graph-panel-title" className={styles.title}>
        {title}
      </h3>
      {children}
    </aside>
  );
}

interface SectionPanelProps {
  section: GraphSection;
  itemsById: Map<string, GraphItem>;
  ghosts: GraphItem[];
  onSelect: (id: string) => void;
  onClose: () => void;
}

/** A main-context section: its approved items, or its capabilities. */
export function GraphSectionPanel({ section, itemsById, ghosts, onSelect, onClose }: SectionPanelProps) {
  const itemButton = (id: string) => {
    const it = itemsById.get(id);
    return (
      <li key={id}>
        <button type="button" className={styles.itemButton} onClick={() => onSelect(id)} disabled={!it} title={it ? undefined : 'Hidden by the filters'}>
          {it && <CategoryIcon category={it.category} size={13} />}
          <span className={styles.itemId}>{id}</span>
          <span className={styles.itemTitle}>{it?.title ?? 'Hidden by the filters'}</span>
        </button>
      </li>
    );
  };

  return (
    <Panel title={section.title} label="Main-context section" onClose={onClose}>
      {section.capabilities ? (
        section.capabilities.length === 0 ? (
          <p className={styles.missing}>
            <FileWarning size={14} aria-hidden="true" /> No capabilities are defined for this product.
          </p>
        ) : (
          <ul className={styles.capabilities}>
            {section.capabilities.map((cap) => (
              <li key={cap.id}>
                <p className={styles.capName}>
                  {cap.name} <span className={styles.count}>{cap.itemIds.length}</span>
                </p>
                {cap.missing ? <p className={styles.missingInline}>No approved context</p> : <ul className={styles.items}>{cap.itemIds.map(itemButton)}</ul>}
              </li>
            ))}
          </ul>
        )
      ) : section.missing ? (
        <p className={styles.missing}>
          <FileWarning size={14} aria-hidden="true" /> No approved context yet. This section stays empty until an item is merged into
          main; nothing is inferred.
        </p>
      ) : (
        <>
          <p className={styles.muted}>Built from {plural(section.itemIds.length, 'approved item', 'approved items')}:</p>
          <ul className={styles.items}>{section.itemIds.map(itemButton)}</ul>
        </>
      )}
      {ghosts.length > 0 && (
        <>
          <p className={styles.muted}>Proposed, not in the main context:</p>
          <ul className={styles.items}>{ghosts.map((g) => itemButton(g.id))}</ul>
        </>
      )}
    </Panel>
  );
}

/** The main context: revision, trigger, health and counts. */
export function GraphCenterPanel({ graph, onClose }: { graph: ContextGraph; onClose: () => void }) {
  const { product } = useShell();
  const c = graph.center;
  const missing = graph.sections.filter((s) => s.missing).length;
  return (
    <Panel title="Main context" label={`Revision ${c.revision}`} onClose={onClose}>
      <p className={styles.muted}>
        Generated{' '}
        <time dateTime={c.generatedAt} title={formatDateTime(c.generatedAt)}>
          {formatRelative(c.generatedAt)}
        </time>{' '}
        · {c.trigger}
      </p>
      <div className={styles.health} data-level={c.health.level}>
        <p className={styles.healthTitle}>{c.health.headline}</p>
        <ul>
          {c.health.reasons.map((r) => (
            <li key={r}>{r}</li>
          ))}
        </ul>
      </div>
      <dl className={styles.counts}>
        <dt>Approved items</dt>
        <dd>{c.itemCount}</dd>
        <dt>Sections without context</dt>
        <dd>{missing}</dd>
        <dt>Conflicting decisions</dt>
        <dd>{c.conflicts}</dd>
        <dt>Stale relationships</dt>
        <dd>{c.staleLinks}</dd>
        <dt>Gaps</dt>
        <dd>{c.gaps}</dd>
      </dl>
      <Link to={`/p/${product.id}/overview`} className={styles.open}>
        Open the main context on the Overview <ArrowRight size={14} aria-hidden="true" />
      </Link>
    </Panel>
  );
}
