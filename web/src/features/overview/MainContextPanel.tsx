import { CircleQuestionMark, FileWarning, Lightbulb, Network, Plus, RefreshCw, Scale, TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { apiSend } from '../../api/client';
import type { Category, FeatureRef, MainContext, SectionId } from '../../api/types';
import { useSubmit } from '../../api/useSubmit';
import { capabilityName } from '../../components/items/CapabilityOptions';
import { PlatformBadges } from '../../components/items/Platforms';
import { EpistemicBadge } from '../../components/items/StatusBadges';
import { ItemLink } from '../../components/items/ItemLink';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { Button, ButtonLink } from '../../components/ui/Button';
import { FormError } from '../../components/ui/Field';
import { formatDateTime, formatRelative } from '../../lib/format';
import { plural } from '../../lib/labels';
import styles from './MainContextPanel.module.css';

/** The category suggested when contributing to an empty section. */
const sectionCategory: Partial<Record<SectionId, Category>> = {
  purpose: 'product_goal',
  users: 'user_need',
  scope: 'scope',
  business_rules: 'business_rule',
  ux: 'ux_design',
  engineering: 'coding_conventions',
  backend: 'architecture',
  clients: 'client_architecture',
  qa_acceptance: 'acceptance_criteria',
};

interface MainContextPanelProps {
  mainContext: MainContext;
  /** Set to show a feature branch's context: main plus the feature's approved changes. */
  feature?: FeatureRef;
  onRegenerated?: () => void;
}

/**
 * The generated main context. It is built only from approved, active items;
 * every entry links back to its source item and version, and conflicts and
 * gaps are shown rather than resolved. For a feature branch it shows the
 * same generator's output for main plus the feature.
 */
export function MainContextPanel({ mainContext: mc, feature, onRegenerated }: MainContextPanelProps) {
  const { product, membership } = useShell();
  const regenerate = useSubmit();

  const onRegenerate = async () => {
    const result = await regenerate.run(() =>
      apiSend<{ changed: boolean }>('POST', `/api/products/${product.id}/main-context/regenerate`),
    );
    if (result) onRegenerated?.();
  };
  const titleId = feature ? 'feature-context-title' : 'main-context-title';
  const contributeQuery = feature ? `&feature=${encodeURIComponent(feature.id)}` : '';

  return (
    <section className={styles.panel} aria-labelledby={titleId}>
      <header className={styles.header}>
        <div>
          <h2 id={titleId} className={styles.title}>
            {feature ? 'Feature context' : 'Main context'}
          </h2>
          {feature ? (
            <p className={styles.subtitle}>
              Main plus the approved changes of {feature.name}: {plural(mc.sources.length, 'item', 'items')}. None of the feature's
              changes are in main until the feature is merged.
            </p>
          ) : (
            <p className={styles.subtitle}>
              Generated from {plural(mc.sources.length, 'approved item', 'approved items')} in main. Drafts, pending reviews,
              contributions awaiting merge and rejected ones are never included.
            </p>
          )}
          <p className={styles.meta}>
            {!feature && (
              <>
                Revision {mc.revision} · generated{' '}
                <time dateTime={mc.generatedAt} title={formatDateTime(mc.generatedAt)}>
                  {formatRelative(mc.generatedAt)}
                </time>{' '}
                ·{' '}
              </>
            )}
            {mc.trigger} · <span title="Deterministic generation from structured content. No AI summary.">{mc.generator}</span>
          </p>
        </div>
        {!feature && (
          <div className={styles.actions}>
            <ButtonLink to={`/p/${product.id}/graph`} size="sm" icon={Network}>
              View as graph
            </ButtonLink>
            {membership && (
              <Button size="sm" icon={RefreshCw} onClick={onRegenerate} busy={regenerate.submitting}>
                Regenerate
              </Button>
            )}
          </div>
        )}
      </header>
      <FormError message={regenerate.error?.message} />

      {mc.conflicts.length > 0 && (
        <Callout tone="danger" icon={Scale} title={`${plural(mc.conflicts.length, 'conflicting decision', 'conflicting decisions')}`}>
          <p className={styles.calloutIntro}>Approved items state different values. Contexta does not pick one; the owners must decide.</p>
          <ul className={styles.conflicts}>
            {mc.conflicts.map((c) => (
              <li key={c.key}>
                <code className={styles.factKey}>{c.key}</code>
                <ul>
                  {c.claims.map((cl) => (
                    <li key={cl.itemId}>
                      <strong>{cl.value}</strong> in <ItemLink id={cl.itemId} title={cl.itemTitle} /> v{cl.version}
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        </Callout>
      )}

      <div className={styles.sections}>
        {mc.sections.map((section) => (
          <section key={section.id} className={styles.section} aria-labelledby={`section-${section.id}`} data-missing={section.missing || undefined}>
            <h3 id={`section-${section.id}`} className={styles.sectionTitle}>
              {section.title}
              {section.missing && (
                <Badge tone="warn" icon={FileWarning}>
                  Missing
                </Badge>
              )}
            </h3>
            {section.id === 'capabilities' ? (
              mc.capabilities.length === 0 ? (
                <Missing text="No capabilities are defined for this product." action={<Link to={`/p/${product.id}/team`}>Add a capability</Link>} />
              ) : (
                <ul className={styles.capabilities}>
                  {mc.capabilities.map((cap) => (
                    <li key={cap.id}>
                      <span className={styles.capName}>{cap.name}</span>
                      {cap.missing ? (
                        <span className={styles.missingInline}>No approved context</span>
                      ) : (
                        <span className={styles.capItems}>
                          {cap.itemIds.map((id) => (
                            <ItemLink key={id} id={id} />
                          ))}
                        </span>
                      )}
                    </li>
                  ))}
                </ul>
              )
            ) : section.missing ? (
              <Missing
                text="No approved context yet. This section stays empty until an item is merged into main; nothing is inferred."
                action={
                  membership && sectionCategory[section.id] ? (
                    <Link to={`/p/${product.id}/contribute/new?category=${sectionCategory[section.id]}${contributeQuery}`}>
                      <Plus size={13} aria-hidden="true" /> Contribute
                    </Link>
                  ) : undefined
                }
              />
            ) : (
              <ul className={styles.entries}>
                {section.entries.map((e) => (
                  <li key={e.itemId} className={styles.entry}>
                    <div className={styles.entryHead}>
                      <ItemLink id={e.itemId} title={e.title} />
                      <span className={styles.version}>v{e.version}</span>
                      <PlatformBadges platforms={e.platforms} />
                      {e.epistemic !== 'decided' && <EpistemicBadge state={e.epistemic} />}
                      {e.staleLinks > 0 && (
                        <Badge tone="warn" icon={TriangleAlert}>
                          Stale link
                        </Badge>
                      )}
                    </div>
                    <p className={styles.entrySummary}>{e.summary}</p>
                    <p className={styles.entryMeta}>{capabilityName(product, e.capability)}</p>
                    {e.facts.length > 0 && (
                      <ul className={styles.facts} aria-label="Key facts">
                        {e.facts.map((f) => (
                          <li key={f.key}>
                            <code>{f.key}</code> = {f.value}
                          </li>
                        ))}
                      </ul>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </section>
        ))}
      </div>

      <div className={styles.notes}>
        <NoteList title="Unresolved questions" icon={CircleQuestionMark} tone="danger" empty="No unresolved questions.">
          {mc.openQuestions.map((q) => (
            <li key={`${q.itemId}-${q.text}`}>
              <ItemLink id={q.itemId} title={q.itemTitle} />
              <p>{q.text}</p>
              <p className={styles.noteMeta}>Owner: {q.owner.name}</p>
            </li>
          ))}
        </NoteList>
        <NoteList title="Assumptions" icon={Lightbulb} tone="info" empty="No assumptions.">
          {mc.assumptions.map((a) => (
            <li key={`${a.itemId}-${a.text}`}>
              <ItemLink id={a.itemId} title={a.itemTitle} />
              <p>{a.text}</p>
            </li>
          ))}
        </NoteList>
        <NoteList title="Missing information" icon={FileWarning} tone="warn" empty="Nothing is missing.">
          {mc.gaps
            .filter((g) => g.kind !== 'empty_section')
            .map((g) => (
              <li key={`${g.kind}-${g.itemId ?? g.capabilityId ?? g.section}`}>
                {g.itemId && <ItemLink id={g.itemId} />}
                <p>{g.message}</p>
              </li>
            ))}
        </NoteList>
        <NoteList title="Stale relationships" icon={TriangleAlert} tone="warn" empty="All relationships are verified against current versions.">
          {mc.staleLinks.map((l) => (
            <li key={`${l.from}-${l.type}-${l.to}`}>
              <span className={styles.linkPair}>
                <ItemLink id={l.from} /> → <ItemLink id={l.to} />
              </span>
              <p>{l.staleReason}</p>
            </li>
          ))}
        </NoteList>
      </div>

      <details className={styles.sources}>
        <summary>
          Sources: {plural(mc.sources.length, 'item version', 'item versions')} · fingerprint <code>{mc.fingerprint}</code>
        </summary>
        <ul>
          {mc.sources.map((s) => (
            <li key={s.itemId}>
              <ItemLink id={s.itemId} title={s.title} /> <span className={styles.version}>v{s.version}</span>{' '}
              <code className={styles.hash}>{s.contentHash}</code>
            </li>
          ))}
        </ul>
      </details>
    </section>
  );
}

function Missing({ text, action }: { text: string; action?: ReactNode }) {
  return (
    <p className={styles.missing}>
      {text} {action}
    </p>
  );
}

interface CalloutProps {
  tone: 'danger' | 'warn' | 'info';
  icon: typeof Scale;
  title: string;
  children: ReactNode;
}

function Callout({ tone, icon: Icon, title, children }: CalloutProps) {
  return (
    <div className={styles.callout} data-tone={tone} role="note">
      <p className={styles.calloutTitle}>
        <Icon size={15} aria-hidden="true" />
        {title}
      </p>
      {children}
    </div>
  );
}

interface NoteListProps {
  title: string;
  icon: typeof Scale;
  tone: 'danger' | 'warn' | 'info';
  empty: string;
  children: ReactNode[];
}

function NoteList({ title, icon: Icon, tone, empty, children }: NoteListProps) {
  return (
    <section className={styles.noteList} aria-label={title}>
      <h3 className={styles.noteTitle} data-tone={tone}>
        <Icon size={14} aria-hidden="true" />
        {title}
        <span className={styles.count}>{children.length}</span>
      </h3>
      {children.length === 0 ? <p className={styles.noteEmpty}>{empty}</p> : <ul>{children}</ul>}
    </section>
  );
}
