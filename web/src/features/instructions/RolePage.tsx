import { Bot, FileUp, ShieldAlert, TriangleAlert } from 'lucide-react';
import { Link, useParams, useSearchParams } from 'react-router';
import type { DraftSummary, DraftView, RoleInstructionsRow, RoleInstructionsView } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { ButtonLink } from '../../components/ui/Button';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { plural } from '../../lib/labels';
import { NotFoundPage } from '../../pages/NotFoundPage';
import { RunStatus } from '../generated/AIRunStatus';
import { DraftMeta, DraftReview } from '../generated/DraftPage';
import { roleStatusDetail, roleStatusText, roleStatusTone } from '../generated/documentText';
import { GenerateRoleInstructions } from './GenerateRoleInstructions';
import { MainContextLine, RoleExport, roleInstructionsCopy, useRoleRun } from './RoleInstructionsPage';
import styles from './RoleInstructions.module.css';

/**
 * Route: /p/:productId/instructions/:roleId, optionally ?draft=RID-…. One
 * role's instructions: its label, Generate when a new main context was
 * approved, Export, and the draft under review, by default the one for the
 * active main context, with the selection for fixes, the revisions and their
 * tokens, and Approve for the team's supervisor.
 */
export function RolePage() {
  const { roleId = '' } = useParams();
  const [params] = useSearchParams();
  const { product, membership } = useShell();
  const { actorId } = useActor();
  const list = useApi<RoleInstructionsView>(membership ? `/api/products/${product.id}/role-instructions` : null, actorId);
  const role = product.roles.find((r) => r.id === roleId);
  const row = list.data?.roles.find((r) => r.role === roleId);
  // The role's newest draft is needed only when none is asked for and none is for the active or approved
  // instructions; the draft's own History card lists them all.
  const needHistory = Boolean(row) && !params.get('draft') && !row?.draft && !row?.approved;
  const history = useApi<{ drafts: DraftSummary[] }>(
    needHistory ? `/api/products/${product.id}/generated?kind=role_instructions&role=${encodeURIComponent(roleId)}` : null,
    actorId,
  );
  // The draft below follows its own fixes; this page follows generations.
  const { run, setRun, started, running } = useRoleRun(
    list.data,
    () => {
      list.refresh();
      history.refresh();
    },
    (r) => r.action === 'generate',
  );

  if (!role) return <NotFoundPage />;
  const title = `${role.name} instructions`;
  if (!membership) {
    return (
      <div className={styles.page}>
        <PageHeader eyebrow={product.name} title={title} />
        <EmptyState icon={Bot} title={`Role instructions are for members of ${product.name}`} message="Each role's instructions are shown to its members and its team's supervisor." />
      </div>
    );
  }
  if (list.loading) return <LoadingState label={`Loading the ${role.name} instructions…`} />;
  if (list.error) return <ErrorState title={`The ${role.name} instructions could not be loaded`} message={list.error.message} onRetry={list.reload} />;
  if (!list.data) return null;
  if (!row) {
    return (
      <div className={styles.page}>
        <PageHeader eyebrow={product.name} title={title} />
        <EmptyState icon={ShieldAlert} title={`The ${role.name} instructions aren't shown to you`} message={list.data.visibility} />
      </div>
    );
  }

  // The draft to review: the one asked for, else the one for the active main context, else the newest approved, else the newest.
  const draftId = params.get('draft') ?? row.draft ?? row.approved ?? history.data?.drafts[0]?.id;
  const offerGenerate = row.status === 'new_main_context' || row.status === 'approved_outdated';
  const detail = roleStatusDetail(row);

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title={title}
        description={<>{row.note}</>}
        meta={
          <span className={styles.meta}>
            <Badge tone={roleStatusTone[row.status]}>{roleStatusText[row.status]}</Badge>
            {detail && <span className={styles.detail}>{detail}</span>}
            <MainContextLine view={list.data} />
          </span>
        }
        actions={<RoleExport row={row} />}
      />
      <p className={styles.muted}>
        {roleInstructionsCopy} <Link to={`/p/${product.id}/instructions`}>All role instructions</Link>
      </p>
      <p className={styles.counts}>
        Built from {plural(row.contextItems, 'item the role writes', 'items the role writes')}, sent in full;{' '}
        {plural(row.reading, 'item it reads', 'items it reads')} and {plural(row.dependencies, 'linked item', 'linked items')}, sent as
        summaries. <Link to={`/p/${product.id}/guide?role=${encodeURIComponent(row.role)}`}>What the role writes and reads</Link>
      </p>

      {run && run.state !== 'done' && (!run.role || run.role === row.role) && (
        <RunStatus
          run={run}
          productId={product.id}
          onCanceled={(canceled) => {
            setRun(canceled);
            list.refresh();
          }}
        />
      )}
      {row.notice && (
        <p className={styles.newContext} role="note">
          <TriangleAlert size={14} aria-hidden="true" />
          {row.notice}
        </p>
      )}
      {offerGenerate && <GenerateRoleInstructions row={row} running={running} onStarted={started} />}

      {draftId ? (
        <RoleDraft
          key={draftId}
          draftId={draftId}
          row={row}
          onReload={() => {
            list.refresh();
            history.refresh();
          }}
        />
      ) : (
        <NoDraft row={row} />
      )}
    </div>
  );
}

function RoleDraft({ draftId, row, onReload }: { draftId: string; row: RoleInstructionsRow; onReload: () => void }) {
  const { product } = useShell();
  const { actorId } = useActor();
  const draft = useApi<DraftView>(`/api/products/${product.id}/generated/${encodeURIComponent(draftId)}`, actorId);
  if (draft.loading) return <LoadingState label={`Loading ${draftId}…`} />;
  if (draft.error) return <ErrorState title={`${draftId} could not be loaded`} message={draft.error.message} onRetry={draft.reload} />;
  const d = draft.data;
  if (!d) return null;
  const forActive = d.id === row.draft;
  return (
    <section className={styles.draft} aria-labelledby="role-draft-title">
      <div className={styles.draftHead}>
        <h2 id="role-draft-title" className={styles.draftTitle}>
          {d.id}
        </h2>
        <DraftMeta draft={d} />
        {d.status === 'approved' && <RoleExport row={row} draft={d.id} />}
      </div>
      {!forActive && row.draft && (
        <p className={styles.muted}>
          An earlier draft of the {row.name} instructions. <Link to={`?draft=${encodeURIComponent(row.draft)}`}>Open {row.draft}</Link>, the
          draft for the active main context.
        </p>
      )}
      <DraftReview
        draft={d}
        onReload={() => {
          draft.refresh();
          onReload();
        }}
      />
    </section>
  );
}

/** No draft yet: why, and where to go next. */
function NoDraft({ row }: { row: RoleInstructionsRow }) {
  const { product } = useShell();
  if (row.status === 'no_context') {
    return (
      <EmptyState
        icon={FileUp}
        title={`The ${row.name} role has no approved context yet`}
        message="Role instructions are written from the context a role writes. Once some is merged and a main context is approved, they can be generated."
        action={
          <ButtonLink to={`/p/${product.id}/guide?role=${encodeURIComponent(row.role)}`} icon={FileUp}>
            What the role writes
          </ButtonLink>
        }
      />
    );
  }
  return <EmptyState icon={Bot} title={`No ${row.name} instructions yet`} message="Until there are approved instructions, the role's export is its rules-engine view." />;
}
