import { CircleQuestionMark, Cog, FileWarning, Lightbulb, Network, Plus, Scale, TriangleAlert } from 'lucide-react';
import { useState, type KeyboardEvent, type ReactNode } from 'react';
import { Link } from 'react-router';
import type { Category, FeatureRef, MainContext, SectionId } from '../../api/types';
import { capabilityName } from '../../components/items/CapabilityOptions';
import { PlatformBadges } from '../../components/items/Platforms';
import { EpistemicBadge } from '../../components/items/StatusBadges';
import { ItemLink } from '../../components/items/ItemLink';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { ButtonLink } from '../../components/ui/Button';
import { formatDateTime, formatRelative } from '../../lib/format';
import { plural } from '../../lib/labels';
import { ApprovedMainContext, DocumentStatus } from './AIMainContext';
import { MainContextExports } from './MainContextExports';
import styles from './MainContextPanel.module.css';

/** The category suggested when contributing to an uncovered section. */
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
  /** Reloads the main context, for example when a generation run ends. */
  onChanged?: () => void;
}

/** States that the view comes from the rules engine, not from AI. */
export const rulesEngineCopy = 'Rules engine · recalculated automatically from merged items. No AI.';
const featureRulesEngineCopy = "Rules engine · recalculated automatically from main and the feature's approved changes. No AI.";

type View = 'approved' | 'rules';

const viewLabel: Record<View, string> = {
  approved: 'Approved main context',
  rules: 'Rules-engine view',
};

/**
 * The main context. On main it has two views: the approved AI-written main
 * context, the default once a version is active, and the rules engine's
 * view. For a feature branch it shows only the rules engine's view of main
 * plus the feature.
 */
export function MainContextPanel({ mainContext: mc, feature, onChanged }: MainContextPanelProps) {
  const { product, membership } = useShell();
  const [chosen, setChosen] = useState<View>();
  const titleId = feature ? 'feature-context-title' : 'main-context-title';
  const active = feature ? null : (mc.active ?? null);
  // Members read the approved version first; others can only read the rules-engine view.
  const view: View = active ? (chosen ?? (membership ? 'approved' : 'rules')) : 'rules';
  const views: View[] = ['approved', 'rules'];

  const onTabKey = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    e.preventDefault();
    const next = view === 'approved' ? 'rules' : 'approved';
    setChosen(next);
    document.getElementById(`${titleId}-tab-${next}`)?.focus();
  };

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
              Built from {plural(mc.sources.length, 'approved item', 'approved items')} in main. Drafts, pending reviews,
              contributions awaiting merge and rejected ones are never included.
            </p>
          )}
        </div>
        {!feature && (
          <div className={styles.actions}>
            <ButtonLink to={`/p/${product.id}/graph`} size="sm" icon={Network}>
              View as graph
            </ButtonLink>
          </div>
        )}
      </header>

      {!feature && <DocumentStatus mainContext={mc} onChanged={onChanged} />}

      {active ? (
        <>
          <div className={styles.tabs} role="tablist" aria-label="Main context views">
            {views.map((v) => (
              <button
                key={v}
                type="button"
                role="tab"
                id={`${titleId}-tab-${v}`}
                aria-selected={view === v}
                aria-controls={`${titleId}-view`}
                tabIndex={view === v ? 0 : -1}
                className={styles.tab}
                onClick={() => setChosen(v)}
                onKeyDown={onTabKey}
              >
                {viewLabel[v]}
              </button>
            ))}
          </div>
          <div id={`${titleId}-view`} role="tabpanel" aria-labelledby={`${titleId}-tab-${view}`} className={styles.view}>
            {view === 'approved' ? <ApprovedMainContext active={active} /> : <RulesEngineView mainContext={mc} />}
          </div>
        </>
      ) : (
        <RulesEngineView mainContext={mc} feature={feature} />
      )}

      {!feature && <MainContextExports active={active} />}
    </section>
  );
}

/**
 * The rules engine's view of the main context. It is built only from
 * approved, active items and recalculated whenever they change; every entry
 * links back to its source item and version, and conflicts and gaps are
 * shown rather than resolved. Only covered sections are shown; the others
 * are listed as not covered yet.
 */
function RulesEngineView({ mainContext: mc, feature }: MainContextPanelProps) {
  const { product, membership } = useShell();
  const titleId = feature ? 'feature-context-title' : 'main-context-title';
  const contributeQuery = feature ? `&feature=${encodeURIComponent(feature.id)}` : '';
  const covered = mc.sections.filter((s) => !s.missing);

  return (
    <>
      <div>
        <p className={styles.engine}>
          <Cog size={13} aria-hidden="true" />
          {feature ? featureRulesEngineCopy : rulesEngineCopy}
        </p>
        <p className={styles.meta}>
          <strong className={styles.coverage}>
            {mc.coverage.covered} of {plural(mc.coverage.total, 'section', 'sections')} covered
          </strong>{' '}
          ·{' '}
          {!feature && (
            <>
              Revision {mc.revision} · updated{' '}
              <time dateTime={mc.generatedAt} title={formatDateTime(mc.generatedAt)}>
                {formatRelative(mc.generatedAt)}
              </time>{' '}
              ·{' '}
            </>
          )}
          {mc.trigger} · {mc.generator}
        </p>
      </div>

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
        {covered.length === 0 && <p className={styles.noneCovered}>No section has approved context yet.</p>}
        {covered.map((section) => (
          <section key={section.id} className={styles.section} aria-labelledby={`section-${section.id}`}>
            <h3 id={`section-${section.id}`} className={styles.sectionTitle}>
              {section.title}
            </h3>
            {section.id === 'capabilities' ? (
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

      {mc.coverage.missing.length > 0 && (
        <section className={styles.uncovered} aria-labelledby={`${titleId}-uncovered`}>
          <h3 id={`${titleId}-uncovered`} className={styles.uncoveredTitle}>
            Not covered yet
          </h3>
          <p className={styles.uncoveredIntro}>
            No approved context exists for these sections, so they are left out. Nothing about them is inferred.
          </p>
          <ul className={styles.uncoveredList}>
            {mc.coverage.missing.map((s) => (
              <li key={s.id}>
                {s.title}
                {membership && s.id === 'capabilities' && <Link to={`/p/${product.id}/team`}>Add a capability</Link>}
                {membership && sectionCategory[s.id] && (
                  <Link
                    to={`/p/${product.id}/contribute/new?category=${sectionCategory[s.id]}${contributeQuery}`}
                    aria-label={`Contribute to ${s.title}`}
                  >
                    <Plus size={13} aria-hidden="true" /> Contribute
                  </Link>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}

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
    </>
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
