import { CircleQuestionMark, FlaskConical, GitPullRequestDraft, Info, Link2, TriangleAlert, Users, Waypoints } from 'lucide-react';
import type { ReactNode } from 'react';
import { Link, useSearchParams } from 'react-router';
import type { ContributionSummary, Impact, ImpactEntry, ItemList } from '../../api/types';
import { useApi } from '../../api/useApi';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { ItemLink } from '../../components/items/ItemLink';
import { ContributionStatusBadge } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { Avatar } from '../../components/ui/Avatar';
import { Badge } from '../../components/ui/Badge';
import { Card } from '../../components/ui/Card';
import { Select } from '../../components/ui/Field';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { categoryLabel } from '../../lib/labels';
import styles from './ImpactPage.module.css';

export function ImpactPage() {
  const { product } = useShell();
  const [params, setParams] = useSearchParams();
  const itemId = params.get('item') ?? '';
  const contributionId = params.get('contribution') ?? '';
  const items = useApi<ItemList>(`/api/products/${product.id}/items?status=approved&limit=500`);
  const revisions = useApi<{ contributions: ContributionSummary[] }>(`/api/products/${product.id}/contributions?status=open`);
  const query = contributionId ? `contribution=${encodeURIComponent(contributionId)}` : itemId ? `item=${encodeURIComponent(itemId)}` : '';
  const impact = useApi<Impact>(query ? `/api/products/${product.id}/impact?${query}` : null);
  const openRevisions = (revisions.data?.contributions ?? []).filter((c) => c.kind === 'update');

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Changes & Impact"
        description="See which context items, owners and QA scenarios a change can affect before it is approved and merged."
      />

      <section className={styles.picker} aria-label="Choose a change">
        <label className={styles.pickerField}>
          <span>Analyze an approved item</span>
          <Select value={contributionId ? '' : itemId} onChange={(e) => setParams(e.target.value ? { item: e.target.value } : {}, { replace: true })}>
            <option value="">Choose an item</option>
            {(items.data?.items ?? []).map((it) => (
              <option key={it.id} value={it.id}>
                {it.id} · {it.title}
              </option>
            ))}
          </Select>
        </label>
        {openRevisions.length > 0 && (
          <div className={styles.revisions}>
            <span>Or a proposed revision</span>
            <ul>
              {openRevisions.map((c) => (
                <li key={c.id}>
                  <button
                    type="button"
                    aria-pressed={contributionId === c.id}
                    onClick={() => setParams({ contribution: c.id }, { replace: true })}
                  >
                    <GitPullRequestDraft size={14} aria-hidden="true" />
                    {c.id} · {c.itemId}: {c.title}
                  </button>
                </li>
              ))}
            </ul>
          </div>
        )}
      </section>

      <p className={styles.method} role="note">
        <Info size={15} aria-hidden="true" />
        Deterministic analysis of explicit relationships only. Contexta does not use AI here and does not guess at connections that are not
        recorded.
      </p>

      {!query ? (
        <EmptyState icon={Waypoints} title="Choose a change to analyze" message="Pick an approved item or an open revision above." />
      ) : impact.loading ? (
        <LoadingState label="Following relationships…" />
      ) : impact.error ? (
        <ErrorState title="The impact could not be analyzed" message={impact.error.message} onRetry={impact.reload} />
      ) : impact.data ? (
        <ImpactReport impact={impact.data} />
      ) : null}
    </div>
  );
}

function ImpactReport({ impact }: { impact: Impact }) {
  const { product } = useShell();
  const o = impact.origin;
  return (
    <div className={styles.report}>
      <Card title="Change origin">
        <div className={styles.origin}>
          <p className={styles.originTitle}>
            <CategoryIcon category={o.category} />
            <ItemLink id={o.id} title={o.title} />
            {o.official && <span className={styles.version}>v{o.version}</span>}
          </p>
          <p className={styles.muted}>
            {categoryLabel[o.category]} · owner {o.owner.name} ({o.owner.roleName})
          </p>
          {impact.contribution && (
            <p className={styles.contribution}>
              Proposed by {impact.contribution.contributor.name} in{' '}
              <Link to={`/p/${product.id}/reviews/${impact.contribution.id}`}>{impact.contribution.id}</Link>{' '}
              <ContributionStatusBadge status={impact.contribution.status} />
            </p>
          )}
          {impact.factChanges.length > 0 && (
            <table className={styles.facts}>
              <caption>Changed facts</caption>
              <tbody>
                {impact.factChanges.map((f) => (
                  <tr key={f.key}>
                    <th scope="row">
                      <code>{f.key}</code>
                    </th>
                    <td className={styles.before}>{f.before || '—'}</td>
                    <td>→</td>
                    <td className={styles.after}>{f.after || 'removed'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </Card>

      <div className={styles.grid}>
        <Section
          title="Directly connected"
          icon={Link2}
          tone="accent"
          hint="These items declare an explicit relationship to the changed item. They are certainly connected; their owners should check them."
          count={impact.direct.length}
          empty="No item declares a relationship to this item."
        >
          {impact.direct.map((e) => (
            <ImpactRow key={e.item.id} entry={e} />
          ))}
        </Section>
        <Section
          title="Possibly affected (needs review)"
          icon={Waypoints}
          tone="violet"
          hint="Reached only through other items. The change may or may not reach them; a person has to decide."
          count={impact.indirect.length}
          empty="No indirect dependents."
        >
          {impact.indirect.map((e) => (
            <ImpactRow key={e.item.id} entry={e} />
          ))}
        </Section>
      </div>

      <div className={styles.grid}>
        <Section title="Teams and owners to involve" icon={Users} tone="accent" count={impact.owners.length} empty="No other owners are affected.">
          {impact.owners.map((ow) => (
            <li key={ow.person.id} className={styles.owner}>
              <Avatar person={ow.person} size={26} />
              <div>
                <p className={styles.ownerName}>{ow.person.name}</p>
                <p className={styles.muted}>{ow.roles.map((r) => r.name).join(', ')}</p>
                <p className={styles.ownerItems}>
                  {ow.itemIds.map((id) => (
                    <ItemLink key={id} id={id} />
                  ))}
                </p>
              </div>
            </li>
          ))}
        </Section>
        <Section
          title="Relationships to re-verify after approval"
          icon={TriangleAlert}
          tone="warn"
          hint="Direct links pinned to the current version. Once the new version is merged they are flagged as stale until their owners re-verify them."
          count={impact.projectedStale.length}
          empty="No links would become stale."
        >
          {impact.projectedStale.map((l) => (
            <li key={`${l.from}-${l.type}-${l.to}`} className={styles.row}>
              <span className={styles.pair}>
                <ItemLink id={l.from} /> {l.type.replace('_', ' ')} <ItemLink id={l.to} />
              </span>
              <p className={styles.reason}>{l.staleReason}</p>
            </li>
          ))}
        </Section>
      </div>

      <div className={styles.grid}>
        <Section title="Stale relationships today" icon={TriangleAlert} tone="warn" count={impact.staleLinks.length} empty="No stale links in the affected area.">
          {impact.staleLinks.map((l) => (
            <li key={`${l.from}-${l.type}-${l.to}`} className={styles.row}>
              <span className={styles.pair}>
                <ItemLink id={l.from} /> → <ItemLink id={l.to} />
              </span>
              <p className={styles.reason}>{l.staleReason}</p>
            </li>
          ))}
        </Section>
        <Section title="Related QA scenarios" icon={FlaskConical} tone="ok" count={impact.qaScenarios.length} empty="No QA scenario is connected to this change.">
          {impact.qaScenarios.map((q) => (
            <li key={q.id} className={styles.row}>
              <ItemLink id={q.id} title={q.title} />
              <p className={styles.muted}>Owner {q.owner.name}</p>
            </li>
          ))}
        </Section>
      </div>

      <Section title="Unresolved questions" icon={CircleQuestionMark} tone="danger" count={impact.openQuestions.length} empty="No unresolved questions in the affected area.">
        {impact.openQuestions.map((q) => (
          <li key={`${q.itemId}-${q.text}`} className={styles.row}>
            <ItemLink id={q.itemId} title={q.itemTitle} />
            <p>{q.text}</p>
            <p className={styles.muted}>Owner {q.owner.name}</p>
          </li>
        ))}
      </Section>
    </div>
  );
}

function ImpactRow({ entry }: { entry: ImpactEntry }) {
  return (
    <li className={styles.row}>
      <span className={styles.rowHead}>
        <CategoryIcon category={entry.item.category} size={13} />
        <ItemLink id={entry.item.id} title={entry.item.title} />
        {entry.certainty === 'explicit' ? <Badge tone="accent">Explicit link</Badge> : <Badge tone="violet">Needs review</Badge>}
        {entry.via.stale && <Badge tone="warn">Already stale</Badge>}
      </span>
      <p className={styles.reason}>{entry.reason}</p>
      <p className={styles.muted}>
        Owner {entry.item.owner.name} ({entry.item.owner.roleName})
      </p>
    </li>
  );
}

interface SectionProps {
  title: string;
  icon: typeof Link2;
  tone: 'accent' | 'violet' | 'warn' | 'ok' | 'danger';
  hint?: string;
  count: number;
  empty: string;
  children: ReactNode;
}

function Section({ title, icon: Icon, tone, hint, count, empty, children }: SectionProps) {
  return (
    <section className={styles.section} aria-label={title}>
      <h2 className={styles.sectionTitle} data-tone={tone}>
        <Icon size={15} aria-hidden="true" />
        {title}
        <span className={styles.count}>{count}</span>
      </h2>
      {hint && <p className={styles.hint}>{hint}</p>}
      {count === 0 ? <p className={styles.empty}>{empty}</p> : <ul className={styles.list}>{children}</ul>}
    </section>
  );
}
