import { Archive, Bot, CircleQuestionMark, GitPullRequestDraft, Lightbulb, Link2, Pencil, ShieldCheck, TriangleAlert, Waypoints } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { Link, useParams } from 'react-router';
import { apiSend } from '../../api/client';
import type { ItemDetail, LinkView, RelationType } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { ActivityList } from '../../components/activity/ActivityList';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { FeatureBadge } from '../../components/items/FeatureBadge';
import { ItemLink } from '../../components/items/ItemLink';
import { capabilityName } from '../../components/items/CapabilityOptions';
import { PlatformBadges } from '../../components/items/Platforms';
import { ApprovalStatusBadge, ContributionStatusBadge, ItemBadges, ValidationBadge } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { Field, FormError, TextArea } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import { Markdown } from '../../components/ui/Markdown';
import { ErrorState, LoadingState } from '../../components/ui/StateViews';
import { formatDate, formatRelative } from '../../lib/format';
import { categoryLabel, incomingRelationLabel, outgoingRelationLabel } from '../../lib/labels';
import styles from './ItemDetailPage.module.css';

const relationOrder: RelationType[] = ['depends_on', 'implements', 'validates'];

export function ItemDetailPage() {
  const { itemId = '' } = useParams();
  const { product, refreshProduct } = useShell();
  const { actorId } = useActor();
  const { data: item, error, loading, reload, refresh } = useApi<ItemDetail>(
    `/api/products/${product.id}/items/${encodeURIComponent(itemId)}`,
    actorId,
  );
  const [archiving, setArchiving] = useState(false);

  if (loading) return <LoadingState label="Loading item…" />;
  if (error) {
    return (
      <ErrorState
        title={error.status === 404 ? `${itemId} was not found` : 'The item could not be loaded'}
        message={error.message}
        onRetry={error.status === 404 ? undefined : reload}
      />
    );
  }
  if (!item) return null;

  const openContribution = item.contributions.find((c) => ['draft', 'pending_review', 'changes_requested', 'awaiting_merge'].includes(c.status));
  const afterChange = () => {
    refresh();
    refreshProduct();
  };

  return (
    <article className={styles.page} aria-labelledby="item-title">
      <header className={styles.header}>
        <p className={styles.kind}>
          <CategoryIcon category={item.category} />
          {categoryLabel[item.category]}
          <span className={styles.id}>
            {item.id}
            {item.official && ` · v${item.version}`}
          </span>
        </p>
        <h1 id="item-title">{item.title}</h1>
        <p className={styles.summary}>{item.summary}</p>
        <div className={styles.badges}>
          <ItemBadges item={item} />
          {item.validation.state !== 'not_applicable' && <ValidationBadge state={item.validation.state} />}
        </div>
        <div className={styles.actions}>
          {item.permissions.canProposeChange && (
            <ButtonLink to={`/p/${product.id}/contribute/new?revise=${item.id}`} icon={Pencil} variant="primary" size="sm">
              Propose a change
            </ButtonLink>
          )}
          {item.official && (
            <ButtonLink to={`/p/${product.id}/impact?item=${item.id}`} icon={Waypoints} size="sm">
              View impact
            </ButtonLink>
          )}
          <ButtonLink to={`/p/${product.id}/explorer?relatedTo=${item.id}&status=all`} icon={Link2} size="sm" variant="ghost">
            Related items
          </ButtonLink>
          {item.permissions.canArchive && !archiving && (
            <Button icon={Archive} size="sm" variant="danger" onClick={() => setArchiving(true)}>
              Archive
            </Button>
          )}
        </div>
        {archiving && <ArchiveForm itemId={item.id} onDone={afterChange} onCancel={() => setArchiving(false)} />}
      </header>

      {!item.official && (
        <div className={styles.notice} role="note">
          <GitPullRequestDraft size={16} aria-hidden="true" />
          <p>
            This item is <strong>not official context</strong>. It only exists in contribution{' '}
            <Link to={`/p/${product.id}/reviews/${item.contributionId}`}>{item.contributionId}</Link> with status{' '}
            <ApprovalStatusBadge status={item.status} />
            {item.feature && (
              <>
                {' '}
                in feature branch <Link to={`/p/${product.id}/features/${item.feature.id}`}>{item.feature.name}</Link>
              </>
            )}
            , and it is excluded from the main context.
          </p>
        </div>
      )}
      {item.official && openContribution && (
        <div className={styles.notice} role="note">
          <GitPullRequestDraft size={16} aria-hidden="true" />
          <p>
            A revision is in progress: <Link to={`/p/${product.id}/reviews/${openContribution.id}`}>{openContribution.id}</Link> by{' '}
            {openContribution.contributor.name}. The content below is the approved version until the revision is approved and merged into main.
          </p>
        </div>
      )}
      {item.archived && (
        <div className={styles.notice} data-tone="muted" role="note">
          <Archive size={16} aria-hidden="true" />
          <p>
            Archived by {item.archived.by.name} on {formatDate(item.archived.at)}: {item.archived.note}
          </p>
        </div>
      )}

      <div className={styles.columns}>
        <div className={styles.main}>
          <Card title="Content">
            <Markdown source={item.body} />
          </Card>
          {item.facts.length > 0 && (
            <Card title="Key facts" description="Structured statements. Different values for the same key across approved items are reported as conflicts.">
              <table className={styles.facts}>
                <tbody>
                  {item.facts.map((f) => (
                    <tr key={f.key}>
                      <th scope="row">
                        <code>{f.key}</code>
                      </th>
                      <td>{f.value}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </Card>
          )}
          {(item.openQuestions.length > 0 || item.assumptions.length > 0) && (
            <Card title="Open questions and assumptions">
              <ul className={styles.notes}>
                {item.openQuestions.map((q) => (
                  <li key={q} data-tone="danger">
                    <CircleQuestionMark size={15} aria-hidden="true" />
                    <span>{q}</span>
                  </li>
                ))}
                {item.assumptions.map((a) => (
                  <li key={a} data-tone="info">
                    <Lightbulb size={15} aria-hidden="true" />
                    <span>{a}</span>
                  </li>
                ))}
              </ul>
            </Card>
          )}
          <Card title="References">
            {item.references.length === 0 ? (
              <p className={styles.muted}>No references attached.</p>
            ) : (
              <ul className={styles.references}>
                {item.references.map((r) => (
                  <li key={`${r.label}-${r.url}`}>
                    {r.url ? (
                      <a href={r.url} target="_blank" rel="noreferrer noopener">
                        {r.label}
                      </a>
                    ) : (
                      r.label
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>

        <div className={styles.aside}>
          <Card title="Details">
            <dl className={styles.details}>
              <dt>Owner</dt>
              <dd>
                {item.owner.name} <span className={styles.muted}>{item.owner.roleName}</span>
              </dd>
              <dt>Capability</dt>
              <dd>{capabilityName(product, item.capability)}</dd>
              <dt>Platforms</dt>
              <dd>
                <PlatformBadges platforms={item.platforms} showShared />
              </dd>
              <dt>Approval</dt>
              <dd>
                {item.approved ? (
                  <>
                    {item.approved.by.name}, {formatDate(item.approved.at)}
                  </>
                ) : (
                  <ApprovalStatusBadge status={item.status} />
                )}
              </dd>
              <dt>Authored by</dt>
              <dd>
                {item.provenance.kind === 'agent' ? (
                  <>
                    <Bot size={14} aria-hidden="true" className={styles.agent} /> {item.provenance.author.name}
                    <span className={styles.muted}>agent, for {item.provenance.onBehalfOf?.name}</span>
                  </>
                ) : (
                  item.provenance.author.name
                )}
              </dd>
              {item.updated && (
                <>
                  <dt>Last change</dt>
                  <dd className={styles.stack}>
                    <span>
                      {formatRelative(item.updated.at)} by {item.updated.by.name}
                    </span>
                    {item.updated.note && <span className={styles.muted}>{item.updated.note}</span>}
                  </dd>
                </>
              )}
              <dt>Validation</dt>
              <dd>{describeValidation(item)}</dd>
              <dt>Content hash</dt>
              <dd>
                <code className={styles.hash}>{item.contentHash}</code>
              </dd>
            </dl>
          </Card>

          <RelationshipsCard item={item} onChanged={afterChange} />

          {item.contributions.length > 0 && (
            <Card title="Contributions">
              <ul className={styles.contributions}>
                {item.contributions.map((c) => (
                  <li key={c.id}>
                    <Link to={`/p/${product.id}/reviews/${c.id}`} className={styles.ctrId}>
                      {c.id}
                    </Link>
                    <ContributionStatusBadge status={c.status} />
                    {c.feature && <FeatureBadge feature={c.feature} />}
                    <span className={styles.muted}>
                      {c.kind === 'update' ? `revision of v${c.baseVersion}` : 'new item'} by {c.contributor.name}
                    </span>
                  </li>
                ))}
              </ul>
            </Card>
          )}

          <Card title="History">
            {item.history.length === 0 ? <p className={styles.muted}>No recorded events.</p> : <ActivityList events={item.history} compact />}
          </Card>
        </div>
      </div>
    </article>
  );
}

function describeValidation(item: ItemDetail): string {
  switch (item.validation.state) {
    case 'validated':
      return `Covered by ${item.validation.currentBy.join(', ')}`;
    case 'outdated':
      return `${item.validation.outdatedBy.join(', ')} checked an older version`;
    case 'unvalidated':
      return 'No QA scenario validates this item';
    default:
      return 'Not validated by QA scenarios';
  }
}

function RelationshipsCard({ item, onChanged }: { item: ItemDetail; onChanged: () => void }) {
  const total = item.outgoing.length + item.incoming.length;
  return (
    <Card title="Relationships" description="Explicit links. A stale link means the other item changed after this link was last verified.">
      {total === 0 ? (
        <p className={styles.muted}>No explicit relationships.</p>
      ) : (
        <div className={styles.relGroups}>
          {relationOrder.map((t) => (
            <RelationGroup
              key={`out-${t}`}
              label={outgoingRelationLabel[t]}
              links={item.outgoing.filter((l) => l.type === t)}
              direction="outgoing"
              item={item}
              onChanged={onChanged}
            />
          ))}
          {relationOrder.map((t) => (
            <RelationGroup
              key={`in-${t}`}
              label={incomingRelationLabel[t]}
              links={item.incoming.filter((l) => l.type === t)}
              direction="incoming"
              item={item}
              onChanged={onChanged}
            />
          ))}
        </div>
      )}
    </Card>
  );
}

interface RelationGroupProps {
  label: string;
  links: LinkView[];
  direction: 'outgoing' | 'incoming';
  item: ItemDetail;
  onChanged: () => void;
}

function RelationGroup({ label, links, direction, item, onChanged }: RelationGroupProps) {
  const { product } = useShell();
  const verify = useSubmit();
  if (links.length === 0) return null;

  const onVerify = async (link: LinkView) => {
    const ok = await verify.run(() =>
      apiSend('POST', `/api/products/${product.id}/items/${item.id}/verify-link`, { target: link.to, type: link.type }),
    );
    if (ok) onChanged();
  };

  return (
    <div>
      <p className={styles.relLabel}>
        {label} <span className={styles.relCount}>{links.length}</span>
      </p>
      <ul className={styles.relations}>
        {links.map((link) => {
          const other = link.other;
          const otherId = direction === 'outgoing' ? link.to : link.from;
          return (
            <li key={`${link.from}-${link.type}-${link.to}`} data-stale={link.stale || undefined}>
              <span className={styles.relHead}>
                {other && <CategoryIcon category={other.category} size={13} />}
                <ItemLink id={otherId} title={other?.title} />
                {other && other.lifecycle !== 'active' && <Badge>{other.lifecycle}</Badge>}
              </span>
              {link.stale && (
                <>
                  <p className={styles.staleReason}>
                    <TriangleAlert size={13} aria-hidden="true" />
                    {link.staleReason}
                  </p>
                  {direction === 'outgoing' && item.permissions.canVerifyLinks && (
                    <Button size="sm" icon={ShieldCheck} onClick={() => onVerify(link)} busy={verify.submitting}>
                      Still valid against v{link.currentVersion}
                    </Button>
                  )}
                </>
              )}
            </li>
          );
        })}
      </ul>
      <FormError message={verify.error?.message} />
    </div>
  );
}

function ArchiveForm({ itemId, onDone, onCancel }: { itemId: string; onDone: () => void; onCancel: () => void }) {
  const { product } = useShell();
  const [reason, setReason] = useState('');
  const submit = useSubmit();
  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (await submit.run(() => apiSend('POST', `/api/products/${product.id}/items/${itemId}/archive`, { reason }))) onDone();
  };
  return (
    <form className={`${form.form} ${styles.archive}`} onSubmit={onSubmit} aria-label={`Archive ${itemId}`}>
      <Field
        label="Why is this item archived?"
        required
        hint="Archived items leave the official context and the main context. Items that depend on it will be flagged."
        error={submit.error?.fieldMessage('reason')}
      >
        {(p) => <TextArea {...p} rows={2} value={reason} onChange={(e) => setReason(e.target.value)} />}
      </Field>
      <FormError message={submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined} />
      <div className={form.actions}>
        <Button type="submit" variant="danger" size="sm" busy={submit.submitting} disabled={!reason.trim()}>
          Archive {itemId}
        </Button>
        <Button size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
