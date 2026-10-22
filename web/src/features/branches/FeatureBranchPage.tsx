import { Archive, CircleCheck, FileUp, GitBranch, GitMerge, GitMergeConflict, PencilLine, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { apiSend } from '../../api/client';
import type { ContributionSummary, FeatureChange, FeatureDetail, FeatureKind, ItemList } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { ActivityList } from '../../components/activity/ActivityList';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { ItemLink } from '../../components/items/ItemLink';
import { PlatformBadges, platformIcon } from '../../components/items/Platforms';
import { ContributionStatusBadge } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { Avatar } from '../../components/ui/Avatar';
import { Badge } from '../../components/ui/Badge';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { Field, FormError, Select } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { formatDate } from '../../lib/format';
import { categoryLabel, featureStatusLabel, platformSections, plural } from '../../lib/labels';
import { MainContextPanel } from '../overview/MainContextPanel';
import { confirmationsText, featureKindLabel, featureProgress, sectionsOf } from './featureText';
import styles from './FeatureBranches.module.css';

/** Route: /p/:productId/features/:featureId. */
export function FeatureBranchPage() {
  const { featureId = '' } = useParams();
  const { product } = useShell();
  const { actorId } = useActor();
  const { data, error, loading, reload, refresh } = useApi<FeatureDetail>(
    `/api/products/${product.id}/features/${encodeURIComponent(featureId)}`,
    actorId,
  );
  const [override, setOverride] = useState<FeatureDetail>();

  if (loading) return <LoadingState label="Loading feature branch…" />;
  if (error) {
    return (
      <ErrorState
        title={error.status === 404 ? 'Feature branch not found' : 'The feature branch could not be loaded'}
        message={error.message}
        onRetry={error.status === 404 ? undefined : reload}
      />
    );
  }
  const f = override && override.id === data?.id ? override : data;
  if (!f) return null;
  return (
    <FeatureView
      feature={f}
      onChanged={(next) => {
        setOverride(next);
        refresh();
      }}
    />
  );
}

function FeatureView({ feature: f, onChanged }: { feature: FeatureDetail; onChanged: (f: FeatureDetail) => void }) {
  const { product, refreshProduct } = useShell();
  const [params] = useSearchParams();
  const imported = Number(params.get('imported') ?? 0);
  const [notice, setNotice] = useState<string>();
  const open = f.status === 'open';
  const base = `/p/${product.id}`;
  const featureQuery = `feature=${encodeURIComponent(f.id)}`;

  const changed = (next: FeatureDetail, message: string) => {
    setNotice(message);
    refreshProduct();
    onChanged(next);
  };

  return (
    <article className={styles.page} aria-labelledby="feature-title">
      <header className={styles.header}>
        <p className={styles.eyebrow}>
          <GitBranch size={15} aria-hidden="true" />
          Feature branch · not a Git branch
        </p>
        <h1 id="feature-title">{f.name}</h1>
        {f.description && <p className={styles.lead}>{f.description}</p>}
        <div className={styles.headerMeta}>
          <Badge tone={f.status === 'open' ? 'violet' : f.status === 'merged' ? 'ok' : 'neutral'}>{featureStatusLabel[f.status]}</Badge>
          <Badge tone="neutral">{featureKindLabel[f.kind]}</Badge>
          <span className={styles.person}>
            <Avatar person={f.createdBy} size={22} /> Started by {f.createdBy.name} on {formatDate(f.createdAt)}
          </span>
          {open && <span className={styles.muted}>{featureProgress(f)}</span>}
          <PlatformBadges platforms={f.platforms} />
        </div>
        {open && f.permissions.canContribute && (
          <div className={styles.headerActions}>
            <ButtonLink to={`${base}/contribute/import?platform=shared&${featureQuery}`} variant="primary" icon={FileUp} size="sm">
              Add context
            </ButtonLink>
            <ButtonLink to={`${base}/contribute/new?${featureQuery}`} icon={PencilLine} size="sm">
              Write manually
            </ButtonLink>
          </div>
        )}
      </header>

      {imported > 0 && (
        <p className={styles.notice} role="status">
          <CircleCheck size={16} aria-hidden="true" />
          Imported {plural(imported, 'draft', 'drafts')} into {f.name}.
        </p>
      )}
      {notice && (
        <p className={styles.notice} role="status">
          <CircleCheck size={16} aria-hidden="true" />
          {notice}
        </p>
      )}
      {f.status === 'merged' && !notice && (
        <div className={styles.banner} data-tone="ok" role="note">
          <GitMerge size={16} aria-hidden="true" />
          <p>
            Merged into main by {f.mergedBy?.name}
            {f.mergedAt && <> on {formatDate(f.mergedAt)}</>}: {plural(f.changedItems, 'item', 'items')} changed.
          </p>
        </div>
      )}
      {f.status === 'closed' && !notice && (
        <div className={styles.banner} role="note">
          <Archive size={16} aria-hidden="true" />
          <p>
            Closed by {f.closedBy?.name}
            {f.closedAt && <> on {formatDate(f.closedAt)}</>}. Its work was archived and nothing reached main.
          </p>
        </div>
      )}

      {open && f.permissions.canChangeKind && <KindChange feature={f} onChanged={changed} />}
      {open && <MergePanel feature={f} onChanged={changed} />}

      <ContributionsBySection feature={f} />
      <ChangesCard feature={f} />
      {f.context && <MainContextPanel mainContext={f.context} feature={{ id: f.id, name: f.name, status: f.status }} />}
      <Card title="Feature activity">
        {f.activity.length === 0 ? (
          <EmptyState compact title="No activity yet" message="Contributions to this feature appear here." />
        ) : (
          <ActivityList events={f.activity} compact />
        )}
      </Card>
    </article>
  );
}

/**
 * A lead turns a technical feature into a product feature at any time, and
 * back while it holds no product context.
 */
function KindChange({ feature: f, onChanged }: { feature: FeatureDetail; onChanged: (f: FeatureDetail, message: string) => void }) {
  const { product } = useShell();
  const submit = useSubmit();
  const next: FeatureKind = f.kind === 'product' ? 'technical' : 'product';
  const change = async () => {
    const result = await submit.run(() =>
      apiSend<FeatureDetail>('PUT', `/api/products/${product.id}/features/${encodeURIComponent(f.id)}/kind`, { kind: next }),
    );
    if (result) onChanged(result, `${f.name} is now a ${featureKindLabel[result.kind].toLowerCase()}.`);
  };
  return (
    <div className={styles.banner} role="note">
      <GitBranch size={16} aria-hidden="true" />
      <div>
        <p>
          {f.kind === 'product'
            ? `A product feature can change any context; merging it needs the confirmation of each supervisor whose context it changed. It holds no product context, so it can become a technical feature, which the ${product.supervisorTitle} merges.`
            : `A technical feature can't change product context; the ${product.supervisorTitle} merges it. Make it a product feature if it needs product context.`}
        </p>
        <Button size="sm" onClick={change} busy={submit.submitting}>
          Make it a {featureKindLabel[next].toLowerCase()}
        </Button>
        <FormError message={submit.error?.message} />
      </div>
    </div>
  );
}

/** What blocks the merge, the confirmations it needs, and the supervisors' merge and close actions. */
function MergePanel({ feature: f, onChanged }: { feature: FeatureDetail; onChanged: (f: FeatureDetail, message: string) => void }) {
  const { product } = useShell();
  const { actorId } = useActor();
  const [confirming, setConfirming] = useState<'merge' | 'close'>();
  const action = useSubmit();
  const path = `/api/products/${product.id}/features/${encodeURIComponent(f.id)}`;
  const inProgress = f.counts.drafts + f.counts.pendingReview + f.counts.changesRequested + f.counts.approved;

  // The supervisors whose context the feature changed confirm its merge; the last confirmation merges it.
  const canConfirm = f.confirmations.some((c) => c.person?.id === actorId && !c.confirmed) || f.permissions.canMerge;
  const waitingFor = (d: FeatureDetail) =>
    d.confirmations
      .filter((c) => !c.confirmed)
      .map((c) => c.person?.name ?? `the ${c.asLabel}`)
      .join(' and ');

  const run = async (kind: 'merge' | 'close') => {
    const result = await action.run(() => apiSend<FeatureDetail>('POST', `${path}/${kind}`));
    if (!result) return;
    setConfirming(undefined);
    onChanged(
      result,
      kind === 'close'
        ? `Closed ${f.name}. Its work was archived and nothing reached main.`
        : result.status === 'merged'
          ? `Merged ${f.name} into main: ${plural(result.changedItems, 'item', 'items')} changed and the rules engine recalculated the main context.`
          : `Confirmed the merge of ${f.name}. It merges once ${waitingFor(result)} confirms.`,
    );
  };

  if (!canConfirm && f.mergeBlockers.length === 0 && !f.permissions.canClose) {
    return (
      <div className={styles.banner} data-tone="info" role="note">
        <GitMerge size={16} aria-hidden="true" />
        <p>Ready to merge into main. Merge: {confirmationsText(f)}.</p>
      </div>
    );
  }

  return (
    <section className={styles.mergePanel} aria-labelledby="merge-title">
      <h2 id="merge-title" className={form.sectionTitle}>
        Merge into main
      </h2>
      {f.mergeBlockers.length > 0 ? (
        <div className={styles.blockers}>
          <p className={styles.muted}>This feature can't be merged yet:</p>
          <ul>
            {f.mergeBlockers.map((b) => (
              <li key={b}>
                <TriangleAlert size={14} aria-hidden="true" />
                {b}
              </li>
            ))}
          </ul>
        </div>
      ) : (
        <p className={styles.muted}>
          Merging writes each of the {plural(f.changedItems, 'changed item', 'changed items')} to main as its next version, marks the
          feature's contributions merged; the rules engine recalculates the main context once.
        </p>
      )}
      {f.confirmations.length > 0 && <p className={styles.muted}>Merge: {confirmationsText(f)}.</p>}
      {confirming === 'merge' ? (
        <div className={styles.confirm}>
          <p>
            {f.permissions.mergesNow
              ? `Merge ${plural(f.changedItems, 'item', 'items')} from ${f.name} into main?`
              : `Confirm that ${f.name} may be merged? It merges into main once every supervisor whose context it changed has confirmed.`}
          </p>
          <div className={form.actions}>
            <Button variant="primary" icon={GitMerge} onClick={() => run('merge')} busy={action.submitting}>
              Confirm merge
            </Button>
            <Button variant="ghost" onClick={() => setConfirming(undefined)} disabled={action.submitting}>
              Cancel
            </Button>
          </div>
        </div>
      ) : confirming === 'close' ? (
        <div className={styles.confirm}>
          <p>
            Close {f.name}?{' '}
            {inProgress > 0
              ? `Its ${plural(inProgress, 'contribution', 'contributions')} in progress, including approved ones, will be archived.`
              : 'Nobody has contributed to it yet.'}{' '}
            Nothing reaches main.
          </p>
          <div className={form.actions}>
            <Button variant="danger" icon={Archive} onClick={() => run('close')} busy={action.submitting}>
              Close feature branch
            </Button>
            <Button variant="ghost" onClick={() => setConfirming(undefined)} disabled={action.submitting}>
              Cancel
            </Button>
          </div>
        </div>
      ) : (
        <div className={form.actions}>
          {canConfirm && (
            <Button variant="primary" icon={GitMerge} onClick={() => setConfirming('merge')} disabled={!f.permissions.canMerge}>
              {f.permissions.canMerge && !f.permissions.mergesNow ? 'Confirm merge' : 'Merge feature'}
            </Button>
          )}
          {f.permissions.canClose && (
            <Button variant="ghost" icon={Archive} onClick={() => setConfirming('close')}>
              Close feature
            </Button>
          )}
        </div>
      )}
      <FormError message={action.error?.message} />
    </section>
  );
}

function ContributionsBySection({ feature: f }: { feature: FeatureDetail }) {
  const { product } = useShell();
  const active = f.contributions.filter((c) => c.status !== 'archived');
  return (
    <Card
      title="Contributions by platform"
      description="Everything contributed to this feature. Approved contributions are already part of the feature's context."
    >
      <div className={styles.sections}>
        {platformSections.map((s) => {
          const Icon = platformIcon[s.id];
          const list = active.filter((c) => sectionsOf(c.platforms).includes(s.id));
          return (
            <section key={s.id} className={styles.section} aria-labelledby={`feature-section-${s.id}`}>
              <h3 id={`feature-section-${s.id}`} className={styles.sectionTitle}>
                <Icon size={15} aria-hidden="true" />
                {s.label}
                <span className={styles.count}>{list.length}</span>
              </h3>
              {list.length === 0 ? (
                <p className={styles.muted}>No {s.label} context yet.</p>
              ) : (
                <ul className={styles.compactList}>
                  {list.map((c) => (
                    <ContributionLine key={c.id} contribution={c} />
                  ))}
                </ul>
              )}
              {f.permissions.canContribute && (
                <Link
                  className={styles.addLink}
                  to={`/p/${product.id}/contribute/import?platform=${s.id}&feature=${encodeURIComponent(f.id)}`}
                  aria-label={`Add ${s.label} context to ${f.name}`}
                >
                  <FileUp size={13} aria-hidden="true" /> Add context
                </Link>
              )}
            </section>
          );
        })}
      </div>
    </Card>
  );
}

function ContributionLine({ contribution: c }: { contribution: ContributionSummary }) {
  const { product } = useShell();
  return (
    <li className={styles.line}>
      <Link to={`/p/${product.id}/reviews/${c.id}`} className={styles.lineTitle}>
        <span className={styles.ids}>
          {c.id} · {c.itemId}
        </span>
        {c.title || 'Untitled'}
      </Link>
      <span className={styles.lineMeta}>
        <ContributionStatusBadge status={c.status} /> {c.kind === 'update' ? 'revision' : 'new'} · {c.contributor.name}
      </span>
    </li>
  );
}

function ChangesCard({ feature: f }: { feature: FeatureDetail }) {
  const { product } = useShell();
  const open = f.status === 'open';
  const conflicts = f.changes.filter((c) => c.conflict);
  return (
    <Card
      title={open ? 'Changes vs main' : 'Changes'}
      description={
        open
          ? 'Items the feature adds or revises, with their approved content compared with main today.'
          : 'Items the feature changed in main.'
      }
      actions={open && f.permissions.canContribute ? <ReviseItem featureId={f.id} /> : undefined}
    >
      {conflicts.length > 0 && (
        <div className={styles.conflicts} role="note" aria-label="Conflicts with main">
          <p className={styles.conflictsTitle}>
            <GitMergeConflict size={15} aria-hidden="true" />
            {plural(conflicts.length, 'conflict', 'conflicts')} with main
          </p>
          <p className={styles.muted}>
            Main changed these items after the feature started from them. Revise each in the feature and rebase it onto main's version.
          </p>
        </div>
      )}
      {f.changes.length === 0 ? (
        <EmptyState compact title="No approved changes yet" message="Approved contributions to this feature appear here." />
      ) : (
        <div className={styles.tableWrap}>
          <table className={styles.table}>
            <thead>
              <tr>
                <th scope="col">Item</th>
                <th scope="col">Change</th>
                <th scope="col">Key facts</th>
                <th scope="col">{open ? 'Status' : 'Merged as'}</th>
              </tr>
            </thead>
            <tbody>
              {f.changes.map((c) => (
                <ChangeRow key={c.itemId} change={c} featureId={f.id} open={open} canContribute={f.permissions.canContribute} productId={product.id} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}

function ChangeRow({
  change: c,
  featureId,
  open,
  canContribute,
  productId,
}: {
  change: FeatureChange;
  featureId: string;
  open: boolean;
  canContribute: boolean;
  productId: string;
}) {
  return (
    <tr data-conflict={c.conflict ? true : undefined}>
      <td>
        <ItemLink id={c.itemId} title={c.title} />
        <p className={styles.cellMeta}>
          <CategoryIcon category={c.category} size={13} /> {categoryLabel[c.category]} <PlatformBadges platforms={c.platforms} />
        </p>
      </td>
      <td className={styles.nowrap}>
        {c.new ? `New, v${c.version} in main` : `v${c.baseVersion} → v${c.version}`}
        <p className={styles.cellMeta}>{plural(c.contributionIds.length, 'approved change', 'approved changes')}</p>
      </td>
      <td>
        {c.factChanges.length === 0 ? (
          <span className={styles.muted}>—</span>
        ) : (
          <ul className={styles.facts}>
            {c.factChanges.map((fc) => (
              <li key={fc.key}>
                <code>{fc.key}</code> {fc.before ?? '—'} → {fc.after ?? 'removed'}
              </li>
            ))}
          </ul>
        )}
      </td>
      <td>
        {!open ? (
          `v${c.version}`
        ) : c.conflict ? (
          <>
            <Badge tone="warn" icon={GitMergeConflict}>
              Conflict
            </Badge>
            <p className={styles.cellMeta}>{c.conflict}.</p>
            {canContribute && (
              <Link to={`/p/${productId}/contribute/new?revise=${encodeURIComponent(c.itemId)}&feature=${encodeURIComponent(featureId)}`}>
                Revise in the feature
              </Link>
            )}
          </>
        ) : (
          <Badge tone="ok" icon={CircleCheck}>
            Ready
          </Badge>
        )}
      </td>
    </tr>
  );
}

/** Starts a revision, in the feature, of an item from the feature's view. */
function ReviseItem({ featureId }: { featureId: string }) {
  const { product } = useShell();
  const navigate = useNavigate();
  const [itemId, setItemId] = useState('');
  const items = useApi<ItemList>(`/api/products/${product.id}/items?status=approved&limit=500&feature=${encodeURIComponent(featureId)}`);
  return (
    <div className={styles.revise}>
      <Field label="Revise an item in this feature">
        {(p) => (
          <Select {...p} value={itemId} onChange={(e) => setItemId(e.target.value)} disabled={!items.data}>
            <option value="">Choose an item</option>
            {(items.data?.items ?? []).map((it) => (
              <option key={it.id} value={it.id}>
                {it.id} · {it.title}
              </option>
            ))}
          </Select>
        )}
      </Field>
      <Button
        size="sm"
        icon={PencilLine}
        disabled={!itemId}
        onClick={() => navigate(`/p/${product.id}/contribute/new?revise=${encodeURIComponent(itemId)}&feature=${encodeURIComponent(featureId)}`)}
      >
        Revise
      </Button>
    </div>
  );
}
