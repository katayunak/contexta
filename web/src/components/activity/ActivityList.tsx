import { Link } from 'react-router';
import type { ActivityEvent } from '../../api/types';
import { formatDateTime, formatRelative } from '../../lib/format';
import { activityLabel } from '../../lib/labels';
import { ItemLink } from '../items/ItemLink';
import { useShell } from '../layout/shellContext';
import { Avatar } from '../ui/Avatar';
import { Badge } from '../ui/Badge';
import styles from './ActivityList.module.css';

/** A timeline of activity events, newest first. */
export function ActivityList({ events, compact }: { events: ActivityEvent[]; compact?: boolean }) {
  const { product } = useShell();
  return (
    <ol className={styles.feed} data-compact={compact || undefined}>
      {events.map((e) => (
        <li key={e.id} className={styles.event}>
          <Avatar person={e.actor} size={compact ? 26 : 28} />
          <div className={styles.body}>
            <p className={styles.line}>
              <span className={styles.actor}>{e.actor.name}</span>
              {e.actor.kind === 'agent' && <Badge tone="accent">Agent</Badge>}
              <span className={styles.kind}>{activityLabel[e.kind]}</span>
              {e.itemId && <ItemLink id={e.itemId} />}
              {e.contributionId && (
                <Link className={styles.ref} to={`/p/${product.id}/reviews/${e.contributionId}`}>
                  {e.contributionId}
                </Link>
              )}
              {e.draftId && (
                <Link className={styles.ref} to={`/p/${product.id}/generated/${encodeURIComponent(e.draftId)}`}>
                  {e.draftId}
                </Link>
              )}
            </p>
            {e.summary && <p className={styles.summary}>{e.summary}</p>}
            <time className={styles.time} dateTime={e.at} title={formatDateTime(e.at)}>
              {formatRelative(e.at)}
            </time>
          </div>
        </li>
      ))}
    </ol>
  );
}
