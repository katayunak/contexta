import { Maximize2, ZoomIn, ZoomOut } from 'lucide-react';
import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react';
import type { ContextGraph, ContributionStatus, GraphItem, GraphLink, GraphSection } from '../../api/types';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { describePlatforms, platformIcon } from '../../components/items/Platforms';
import { describeItemStatus } from '../../components/items/StatusBadges';
import { IconButton } from '../../components/ui/Button';
import { categoryLabel, contributionStatusLabel, platformLabel, plural } from '../../lib/labels';
import { useElementSize } from '../../lib/useElementWidth';
import { NodeMarkers } from '../explorer/map/ContextMap';
import { linkKey, neighbourhood } from '../explorer/map/mapLayout';
import type { GraphSelection } from './graphModel';
import { relationPath, spokePath, type Box, type RadialLayout } from './radialLayout';
import styles from './GraphCanvas.module.css';

interface GraphCanvasProps {
  graph: ContextGraph;
  /** The items and relationships that pass the filters. */
  items: GraphItem[];
  links: GraphLink[];
  layout: RadialLayout;
  filtered: boolean;
  selection: GraphSelection | null;
  onSelect: (selection: GraphSelection | null) => void;
}

interface View {
  k: number;
  x: number;
  y: number;
}

const MIN_ZOOM = 0.15;
const MAX_ZOOM = 2.5;
const ZOOM_STEP = 1.25;
const PAN_STEP = 60;
const EDGE_KINDS = ['depends_on', 'implements', 'validates', 'stale'] as const;

/** Short labels for proposed items, to fit on a node. */
const ghostTag: Partial<Record<ContributionStatus, string>> = {
  draft: 'Draft',
  pending_review: 'In review',
  changes_requested: 'Changes',
  awaiting_merge: 'To merge',
};

const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n));
const place = (b: Box) => ({ left: b.x, top: b.y, width: b.width, height: b.height });

/**
 * The context graph: HTML buttons for nodes over an SVG layer for spokes and
 * relationships, inside one stage that pans and zooms with a CSS transform.
 */
export function GraphCanvas({ graph, items, links, layout, filtered, selection, onSelect }: GraphCanvasProps) {
  const viewportRef = useRef<HTMLDivElement>(null);
  const size = useElementSize(viewportRef);
  const [view, setView] = useState<View>({ k: 1, x: 0, y: 0 });
  const [hoverId, setHoverId] = useState<string | null>(null);
  const drag = useRef<{ px: number; py: number; x: number; y: number; moved: boolean } | null>(null);
  const fitted = useRef<RadialLayout | null>(null);
  const uid = useId().replace(/[^a-zA-Z0-9_-]/g, '');
  const hintId = `${uid}-hint`;

  const fit = useCallback(() => {
    if (!size.width || !size.height) return;
    const k = clamp(Math.min(size.width / layout.width, size.height / layout.height), MIN_ZOOM, 1);
    setView({ k, x: (size.width - layout.width * k) / 2, y: (size.height - layout.height * k) / 2 });
  }, [size.width, size.height, layout.width, layout.height]);

  // Fit once per layout: when the graph or the filters change, not when the inspector opens.
  useLayoutEffect(() => {
    if (!size.width || !size.height || fitted.current === layout) return;
    fitted.current = layout;
    fit();
  }, [layout, size.width, size.height, fit]);

  const zoomAt = useCallback((factor: number, px: number, py: number) => {
    setView((v) => {
      const k = clamp(v.k * factor, MIN_ZOOM, MAX_ZOOM);
      const r = k / v.k;
      return { k, x: px - (px - v.x) * r, y: py - (py - v.y) * r };
    });
  }, []);
  const zoomCenter = (factor: number) => zoomAt(factor, size.width / 2, size.height / 2);

  // Scrolling pans; Ctrl or ⌘ with the wheel (and trackpad pinch) zooms at the pointer.
  useEffect(() => {
    const el = viewportRef.current;
    if (!el) return;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      if (e.ctrlKey || e.metaKey) {
        const rect = el.getBoundingClientRect();
        zoomAt(Math.exp(-e.deltaY * 0.002), e.clientX - rect.left, e.clientY - rect.top);
      } else {
        setView((v) => ({ ...v, x: v.x - e.deltaX, y: v.y - e.deltaY }));
      }
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, [zoomAt]);

  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0 || (e.target as Element).closest('button')) return;
    drag.current = { px: e.clientX, py: e.clientY, x: view.x, y: view.y, moved: false };
    e.currentTarget.setPointerCapture?.(e.pointerId);
  };
  const onPointerMove = (e: PointerEvent<HTMLDivElement>) => {
    const d = drag.current;
    if (!d) return;
    const dx = e.clientX - d.px;
    const dy = e.clientY - d.py;
    if (!d.moved && Math.abs(dx) + Math.abs(dy) < 4) return;
    d.moved = true;
    setView((v) => ({ ...v, x: d.x + dx, y: d.y + dy }));
  };
  const onPointerUp = () => {
    const d = drag.current;
    drag.current = null;
    if (d && !d.moved) onSelect(null); // a click on the background clears the selection
  };

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.target !== e.currentTarget) return;
    const pan: Record<string, [number, number]> = {
      ArrowLeft: [PAN_STEP, 0],
      ArrowRight: [-PAN_STEP, 0],
      ArrowUp: [0, PAN_STEP],
      ArrowDown: [0, -PAN_STEP],
    };
    const step = pan[e.key];
    if (step) {
      e.preventDefault();
      setView((v) => ({ ...v, x: v.x + step[0], y: v.y + step[1] }));
    } else if (e.key === '+' || e.key === '=') {
      zoomCenter(ZOOM_STEP);
    } else if (e.key === '-') {
      zoomCenter(1 / ZOOM_STEP);
    } else if (e.key === '0') {
      fit();
    }
  };

  /** Pans just enough to show a node that received keyboard focus. */
  const reveal = (b: Box) => {
    if (!size.width || !size.height) return;
    setView((v) => {
      const m = 24;
      const left = v.x + b.x * v.k;
      const top = v.y + b.y * v.k;
      const right = left + b.width * v.k;
      const bottom = top + b.height * v.k;
      let { x, y } = v;
      if (left < m) x += m - left;
      else if (right > size.width - m) x -= right - (size.width - m);
      if (top < m) y += m - top;
      else if (bottom > size.height - m) y -= bottom - (size.height - m);
      return x === v.x && y === v.y ? v : { ...v, x, y };
    });
  };

  const sectionOf = useMemo(() => new Map(items.map((it) => [it.id, it.section])), [items]);
  // The hovered or selected item, if it is shown: a filter may hide the selected one.
  const focusItem = [hoverId, selection?.kind === 'item' ? selection.id : null].find((id) => id && layout.items.has(id)) ?? null;
  const activeSection = !focusItem && selection?.kind === 'section' ? selection.id : null;
  const highlighted = useMemo(() => {
    if (focusItem) return neighbourhood(focusItem, links);
    if (activeSection) return new Set(items.filter((it) => it.section === activeSection).map((it) => it.id));
    return null;
  }, [focusItem, activeSection, items, links]);

  const isActive = (l: GraphLink) =>
    focusItem !== null
      ? l.from === focusItem || l.to === focusItem
      : activeSection !== null && (sectionOf.get(l.from) === activeSection || sectionOf.get(l.to) === activeSection);
  // Draw highlighted edges last so they sit on top.
  const edges = links
    .filter((l) => layout.items.has(l.from) && layout.items.has(l.to))
    .sort((a, b) => Number(isActive(a)) - Number(isActive(b)));

  // Tab order: the center, the sections in order, then each section's items as placed.
  const orderedItems = useMemo(() => {
    const rank = new Map(graph.sections.map((s, i) => [s.id, i]));
    return items
      .filter((it) => layout.items.has(it.id))
      .sort((a, b) => {
        const pa = layout.items.get(a.id)!;
        const pb = layout.items.get(b.id)!;
        return rank.get(a.section)! - rank.get(b.section)! || pa.ring - pb.ring || pa.angle - pb.angle;
      });
  }, [items, layout, graph.sections]);

  const center = graph.center;
  const selectedId = selection?.kind === 'item' ? selection.id : null;

  return (
    <div className={styles.frame}>
      <div
        ref={viewportRef}
        className={styles.viewport}
        tabIndex={0}
        role="group"
        aria-label="Context graph"
        aria-describedby={hintId}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={() => (drag.current = null)}
        onKeyDown={onKeyDown}
      >
        <p id={hintId} className="visually-hidden">
          Tab moves through the main context, its sections and their items; Enter opens one. With the canvas focused, arrow keys pan,
          plus and minus zoom and 0 fits the graph. The List view shows the same content as text.
        </p>
        <div
          className={styles.stage}
          style={{ width: layout.width, height: layout.height, transform: `translate(${view.x}px, ${view.y}px) scale(${view.k})` }}
        >
          <svg className={styles.edges} width={layout.width} height={layout.height} aria-hidden="true">
            <defs>
              {EDGE_KINDS.map((kind) => (
                <marker
                  key={kind}
                  id={`${uid}-${kind}`}
                  className={styles.arrow}
                  data-kind={kind}
                  viewBox="0 0 10 10"
                  refX="9"
                  refY="5"
                  markerWidth="7"
                  markerHeight="7"
                  orient="auto"
                >
                  <path d="M 0 1 L 10 5 L 0 9 z" />
                </marker>
              ))}
            </defs>
            {graph.sections.map((s) => {
              const placed = layout.sections.get(s.id);
              if (!placed) return null;
              return (
                <path
                  key={`spoke-${s.id}`}
                  d={spokePath(layout.center, placed)}
                  className={styles.spoke}
                  data-missing={s.missing || undefined}
                  data-dimmed={(activeSection !== null && activeSection !== s.id) || undefined}
                />
              );
            })}
            {orderedItems.map((it) => {
              const section = layout.sections.get(it.section)!;
              const dimmed = highlighted !== null && !highlighted.has(it.id);
              return (
                <path
                  key={`member-${it.id}`}
                  d={spokePath(section, layout.items.get(it.id)!)}
                  className={styles.member}
                  data-ghost={it.ghost || undefined}
                  data-active={activeSection === it.section || focusItem === it.id || undefined}
                  data-dimmed={dimmed || undefined}
                />
              );
            })}
            {edges.map((l) => {
              const active = isActive(l);
              return (
                <path
                  key={linkKey(l)}
                  d={relationPath(layout.items.get(l.from)!, layout.items.get(l.to)!, layout.origin)}
                  className={styles.edge}
                  data-type={l.type}
                  data-stale={l.stale || undefined}
                  data-ghost={l.ghost || undefined}
                  data-active={active || undefined}
                  data-dimmed={(highlighted !== null && !active) || undefined}
                  markerEnd={`url(#${uid}-${l.stale ? 'stale' : l.type})`}
                />
              );
            })}
          </svg>

          <button
            type="button"
            className={styles.center}
            style={place(layout.center)}
            data-health={center.health.level}
            data-selected={selection?.kind === 'center' || undefined}
            aria-pressed={selection?.kind === 'center'}
            aria-label={`Main context, revision ${center.revision}, ${plural(center.itemCount, 'item', 'items')}. ${center.health.headline}.`}
            onClick={() => onSelect({ kind: 'center' })}
            onFocus={() => reveal(layout.center)}
          >
            <span className={styles.centerTitle}>Main context</span>
            <span className={styles.centerMeta}>
              Revision {center.revision} · {plural(center.itemCount, 'item', 'items')}
            </span>
            <span className={styles.health} data-level={center.health.level}>
              {center.health.headline}
            </span>
          </button>

          {graph.sections.map((s) => {
            const placed = layout.sections.get(s.id);
            if (!placed) return null;
            const selected = selection?.kind === 'section' && selection.id === s.id;
            const label = sectionLabel(s, items, filtered);
            return (
              <button
                key={s.id}
                type="button"
                className={styles.section}
                style={place(placed)}
                data-missing={s.missing || undefined}
                data-selected={selected || undefined}
                data-dimmed={(activeSection !== null && !selected) || undefined}
                aria-pressed={selected}
                aria-label={`${s.title} section. ${label}.${s.missing ? ' No approved context.' : ''}`}
                onClick={() => onSelect(selected ? null : { kind: 'section', id: s.id })}
                onFocus={() => reveal(placed)}
              >
                <span className={styles.sectionTitle}>{s.title}</span>
                <span className={styles.sectionCount}>{label}</span>
              </button>
            );
          })}

          {orderedItems.map((it) => {
            const p = layout.items.get(it.id)!;
            const selected = it.id === selectedId;
            const status = it.ghost ? `Proposed, ${contributionStatusLabel[it.status].toLowerCase()}` : describeItemStatus(it);
            return (
              <button
                key={it.id}
                type="button"
                className={styles.item}
                style={place(p)}
                data-ghost={it.ghost || undefined}
                data-selected={selected || undefined}
                data-dimmed={(highlighted !== null && !highlighted.has(it.id)) || undefined}
                data-stale={it.staleLinkCount > 0 || undefined}
                aria-pressed={selected}
                aria-label={`${it.id}, ${it.title}. ${categoryLabel[it.category]}. ${status}. For ${describePlatforms(it.platforms)}.`}
                onClick={() => onSelect({ kind: 'item', id: it.id })}
                onMouseEnter={() => setHoverId(it.id)}
                onMouseLeave={() => setHoverId(null)}
                onFocus={() => {
                  setHoverId(it.id);
                  reveal(p);
                }}
                onBlur={() => setHoverId(null)}
              >
                <span className={styles.itemHead}>
                  <CategoryIcon category={it.category} size={13} />
                  <span className={styles.itemId}>{it.id}</span>
                  {it.platforms.map((pl) => {
                    const Icon = platformIcon[pl];
                    return (
                      <span key={pl} className={styles.platform} title={platformLabel[pl]}>
                        <Icon size={11} aria-hidden="true" />
                      </span>
                    );
                  })}
                  {it.ghost ? <span className={styles.ghostTag}>{ghostTag[it.status] ?? 'Proposed'}</span> : <NodeMarkers item={it} />}
                </span>
                <span className={styles.itemTitle}>{it.title}</span>
              </button>
            );
          })}
        </div>
      </div>

      <div className={styles.controls}>
        <IconButton icon={ZoomIn} label="Zoom in" onClick={() => zoomCenter(ZOOM_STEP)} />
        <IconButton icon={ZoomOut} label="Zoom out" onClick={() => zoomCenter(1 / ZOOM_STEP)} />
        <IconButton icon={Maximize2} label="Fit the graph" onClick={fit} />
      </div>
      <p className={styles.hint} aria-hidden="true">
        Drag or scroll to pan · Ctrl/⌘ + scroll to zoom
      </p>
    </div>
  );
}

/** "7 items", "3 of 7" when filtered, "Missing", or the capability count. */
function sectionLabel(s: GraphSection, items: GraphItem[], filtered: boolean): string {
  if (s.capabilities) {
    return s.missing ? 'Missing' : plural(s.capabilities.length, 'capability', 'capabilities');
  }
  if (s.missing) return 'Missing';
  if (!filtered) return plural(s.itemIds.length, 'item', 'items');
  const shown = items.filter((it) => it.section === s.id && !it.ghost).length;
  return `${shown} of ${s.itemIds.length}`;
}
