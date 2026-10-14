import { CircleQuestionMark, GitPullRequestDraft, Lightbulb, TriangleAlert } from 'lucide-react';
import styles from './MapLegend.module.css';

const lines = [
  { kind: 'depends_on', label: 'Depends on' },
  { kind: 'implements', label: 'Implements' },
  { kind: 'validates', label: 'Validates' },
  { kind: 'stale', label: 'Stale link' },
] as const;

const markers = [
  { kind: 'proposal', label: 'Revision in progress', icon: GitPullRequestDraft },
  { kind: 'stale', label: 'Stale dependency', icon: TriangleAlert },
  { kind: 'unresolved', label: 'Unresolved', icon: CircleQuestionMark },
  { kind: 'assumption', label: 'Assumption', icon: Lightbulb },
] as const;

export function MapLegend() {
  return (
    <div className={styles.legend}>
      <p className="visually-hidden">Legend</p>
      <ul className={styles.group} aria-label="Relationship lines">
        {lines.map(({ kind, label }) => (
          <li key={kind} className={styles.entry}>
            <svg width="22" height="8" aria-hidden="true">
              <line x1="1" y1="4" x2="21" y2="4" className={styles.line} data-kind={kind} />
            </svg>
            {label}
          </li>
        ))}
      </ul>
      <ul className={styles.group} aria-label="Item markers">
        {markers.map(({ kind, label, icon: Icon }) => (
          <li key={kind} className={styles.entry}>
            <span className={styles.marker} data-kind={kind} aria-hidden="true">
              <Icon size={11} strokeWidth={2.4} />
            </span>
            {label}
          </li>
        ))}
      </ul>
    </div>
  );
}
