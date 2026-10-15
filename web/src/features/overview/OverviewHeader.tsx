import { CircleCheck, GitPullRequestDraft, TriangleAlert } from 'lucide-react';
import type { Overview } from '../../api/types';
import styles from './OverviewHeader.module.css';

const healthIcon = {
  attention: TriangleAlert,
  review: GitPullRequestDraft,
  healthy: CircleCheck,
};

export function OverviewHeader({ overview }: { overview: Overview }) {
  const { product, health } = overview;
  const HealthIcon = healthIcon[health.level];

  return (
    <header className={styles.header}>
      <div className={styles.intro}>
        <p className={styles.eyebrow}>Product overview</p>
        <h1>{product.name}</h1>
        <p className={styles.description}>{product.description}</p>
      </div>

      <section className={styles.health} data-level={health.level} aria-label="Context status">
        <p className={styles.healthHeadline}>
          <HealthIcon size={16} aria-hidden="true" />
          {health.headline}
        </p>
        <ul className={styles.reasons}>
          {health.reasons.map((reason) => (
            <li key={reason}>{reason}</li>
          ))}
        </ul>
      </section>
    </header>
  );
}

export function StatTiles({ overview }: { overview: Overview }) {
  const c = overview.counts;
  const tiles = [
    { label: 'Approved items', value: c.approved, hint: `${c.deprecated} deprecated · ${c.archived} archived`, tone: 'ok' },
    {
      label: 'Pending review',
      value: c.pendingReview,
      hint: `${c.awaitingMerge} awaiting merge · ${c.changesRequested} with changes requested`,
      tone: 'violet',
    },
    { label: 'Drafts', value: c.drafts, hint: `${c.rejected} rejected`, tone: 'neutral' },
    { label: 'Conflicts', value: c.conflicts, hint: 'contradicting decisions', tone: 'danger' },
    { label: 'Stale links', value: c.staleLinks, hint: 'need re-verification', tone: 'warn' },
    { label: 'Open questions', value: c.openQuestions, hint: `${c.assumptions} assumptions`, tone: 'danger' },
  ];
  return (
    <dl className={styles.tiles} aria-label="Context counts">
      {tiles.map((t) => (
        <div key={t.label} className={styles.tile} data-tone={t.tone}>
          <dt className={styles.tileLabel}>
            <span className={styles.dot} aria-hidden="true" />
            {t.label}
          </dt>
          <dd className={styles.tileValue}>{t.value}</dd>
          <dd className={styles.tileHint}>{t.hint}</dd>
        </div>
      ))}
    </dl>
  );
}
