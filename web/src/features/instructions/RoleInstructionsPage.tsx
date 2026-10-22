import { Bot, Download, FileBraces, FileSearch, ShieldAlert, Sparkles, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { apiGetText } from '../../api/client';
import type { AIRun, RoleInstructionsRow, RoleInstructionsView, Team } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { FormError } from '../../components/ui/Field';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { saveTextFile } from '../../lib/download';
import { formatDate } from '../../lib/format';
import { plural } from '../../lib/labels';
import { RunStatus, useRun } from '../generated/AIRunStatus';
import { roleStatusDetail, roleStatusText, roleStatusTone } from '../generated/documentText';
import { exportFiles } from '../overview/MainContextExports';
import { GenerateRoleInstructions } from './GenerateRoleInstructions';
import styles from './RoleInstructions.module.css';

/** The page of one role's instructions. */
export function rolePath(productId: string, roleId: string) {
  return `/p/${productId}/instructions/${encodeURIComponent(roleId)}`;
}

/** Says what role instructions are; shown on the page and the role's page. */
export const roleInstructionsCopy =
  "Instructions for each role's coding agent, written by AI from the approved main context and approved by the role's team supervisor: the Product Manager for the product team, the Engineering Manager for the tech team. Until they are approved, a role's export is its rules-engine view.";

const teamOrder: (Team | '')[] = ['product', 'tech', ''];
const teamTitle: Record<Team | '', string> = { product: 'Product team', tech: 'Tech team', '': 'No team' };

/**
 * Follows the product's role-instructions runs: the run shown on the page,
 * and a setter for a run just started here. When a run started here is
 * done, its role's page opens; any other end refreshes the list.
 */
export function useRoleRun(view: RoleInstructionsView | undefined, refresh: () => void) {
  const { product } = useShell();
  const navigate = useNavigate();
  const [startedHere, setStartedHere] = useState<string>();
  const [run, setRun] = useRun(product.id, view?.run, (ended) => {
    refresh();
    if (ended.state === 'done' && ended.id === startedHere && ended.role && ended.result) {
      navigate(`${rolePath(product.id, ended.role)}?draft=${encodeURIComponent(ended.result.draft)}`);
    }
  });
  const started = (r: AIRun) => {
    setStartedHere(r.id);
    setRun(r);
  };
  return { run, setRun, started, running: run?.state === 'running' || Boolean(view?.running) };
}

/**
 * Route: /p/:productId/instructions. The instructions of the roles the acting
 * person is shown (their own roles; the team's roles for its supervisor),
 * each with its label, the notice and Generate when a new main context was
 * approved, Export, and Review and approve for the team's supervisor.
 */
export function RoleInstructionsPage() {
  const { product, membership } = useShell();
  const { actorId } = useActor();
  const result = useApi<RoleInstructionsView>(membership ? `/api/products/${product.id}/role-instructions` : null, actorId);
  const view = result.data;
  const { run, setRun, started, running } = useRoleRun(view, result.refresh);

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Role instructions"
        description={roleInstructionsCopy}
        meta={view && <MainContextLine view={view} />}
      />
      {!membership ? (
        <EmptyState
          icon={Bot}
          title={`Role instructions are for members of ${product.name}`}
          message="Each role's instructions are shown to its members and its team's supervisor."
        />
      ) : result.loading ? (
        <LoadingState label="Loading role instructions…" />
      ) : result.error ? (
        <ErrorState title="Role instructions could not be loaded" message={result.error.message} onRetry={result.reload} />
      ) : view ? (
        <>
          <p className={styles.visibility}>
            <ShieldAlert size={14} aria-hidden="true" />
            {view.visibility}
          </p>
          {run && run.state !== 'done' && (
            <RunStatus
              run={run}
              productId={product.id}
              onCanceled={(canceled) => {
                setRun(canceled);
                result.refresh();
              }}
            />
          )}
          {!view.mainContext && (
            <p className={styles.banner}>
              <Sparkles size={16} aria-hidden="true" />
              <span>
                No main context has been approved yet. Role instructions are generated from the main context the Product Manager and the{' '}
                {product.supervisorTitle} approve, on the <Link to={`/p/${product.id}/overview`}>Overview</Link>. Until then, each role's
                export is its rules-engine view.
              </span>
            </p>
          )}
          {view.roles.length === 0 ? (
            <EmptyState icon={Bot} title="No roles to show" message="You are shown the instructions of the roles you hold." />
          ) : (
            teamOrder.map((team) => {
              const rows = view.roles.filter((r) => r.team === team);
              if (rows.length === 0) return null;
              return (
                <Card
                  key={team || 'none'}
                  title={teamTitle[team]}
                  description={
                    team === ''
                      ? "Custom roles saved before teams existed. A lead picks each one's team on Team & Roles before its instructions can be generated."
                      : `Approved by the ${team === 'product' ? 'Product Manager' : 'Engineering Manager'}.`
                  }
                >
                  <ul className={styles.rows}>
                    {rows.map((r) => (
                      <RoleRow key={r.role} row={r} running={running} onStarted={started} />
                    ))}
                  </ul>
                </Card>
              );
            })
          )}
          <ManifestDownload />
        </>
      ) : null}
    </div>
  );
}

/** The active main context the instructions follow, and whether it is current. */
export function MainContextLine({ view }: { view: RoleInstructionsView }) {
  const { product } = useShell();
  const mc = view.mainContext;
  if (!mc) return <span className={styles.muted}>No approved main context yet</span>;
  return (
    <span className={styles.meta}>
      <span>
        Active main context{' '}
        <Link to={`/p/${product.id}/generated/${encodeURIComponent(mc.draft)}`} className={styles.mono}>
          {mc.draft}
        </Link>
        , approved {formatDate(mc.approvedAt)}
      </span>
      <Badge tone={mc.freshness.current ? 'ok' : 'warn'} title={mc.freshness.reasons.join('; ') || undefined}>
        {mc.freshness.current ? 'Current' : 'Outdated'}
      </Badge>
    </span>
  );
}

function RoleRow({ row: r, running, onStarted }: { row: RoleInstructionsRow; running: boolean; onStarted: (run: AIRun) => void }) {
  const { product } = useShell();
  const detail = roleStatusDetail(r);
  const offerGenerate = r.status === 'new_main_context' || r.status === 'approved_outdated';
  return (
    <li className={styles.row}>
      <div className={styles.rowTop}>
        <div className={styles.rowMain}>
          <Link to={rolePath(product.id, r.role)} className={styles.roleName}>
            {r.name}
          </Link>
          {r.custom && <Badge tone="info">Custom</Badge>}
          <Badge tone={roleStatusTone[r.status]}>{roleStatusText[r.status]}</Badge>
          {detail && <span className={styles.detail}>{detail}</span>}
        </div>
        <div className={styles.rowActions}>
          {r.canApprove && r.draft ? (
            <ButtonLink to={`${rolePath(product.id, r.role)}?draft=${encodeURIComponent(r.draft)}`} size="sm" variant="primary" icon={FileSearch}>
              Review and approve
            </ButtonLink>
          ) : (
            (r.draft || r.approved) && (
              <ButtonLink to={rolePath(product.id, r.role)} size="sm" icon={FileSearch}>
                Review
              </ButtonLink>
            )
          )}
          <RoleExport row={r} />
        </div>
      </div>
      <p className={styles.note}>{r.note}</p>
      <p className={styles.counts}>
        {plural(r.contextItems, 'item it writes', 'items it writes')} · {plural(r.reading, 'item it reads', 'items it reads')} ·{' '}
        {plural(r.dependencies, 'linked item', 'linked items')}
      </p>
      {r.notice && (
        <p className={styles.newContext} role="note">
          <TriangleAlert size={14} aria-hidden="true" />
          {r.notice}
        </p>
      )}
      {offerGenerate && <GenerateRoleInstructions row={r} running={running} onStarted={onStarted} />}
    </li>
  );
}

/** Downloads the role's export: its approved, current instructions, or its rules-engine role view. */
export function RoleExport({ row, draft }: { row: RoleInstructionsRow; draft?: string }) {
  const { product } = useShell();
  const exporting = useSubmit();
  const file = exportFiles.role(product.id, row.role);
  const download = async () => {
    const path = draft ? `${file.path}?draft=${encodeURIComponent(draft)}` : file.path;
    const text = await exporting.run(() => apiGetText(path));
    if (text !== undefined) saveTextFile(row.file || file.name, text, file.type);
  };
  const what = draft ? draft : row.status === 'approved_current' ? 'instructions' : 'role view';
  return (
    <span className={styles.export}>
      <Button size="sm" icon={Download} onClick={download} busy={exporting.submitting} aria-label={`Export ${row.name} ${what} (.md)`}>
        {draft ? `Export ${draft} (.md)` : 'Export (.md)'}
      </Button>
      <FormError message={exporting.error?.message} />
    </span>
  );
}

/** The manifest lists every exported document, so a script can check whether a committed export is current. */
function ManifestDownload() {
  const { product } = useShell();
  const exporting = useSubmit();
  const file = exportFiles.manifest(product.id);
  const download = async () => {
    const text = await exporting.run(() => apiGetText(file.path));
    if (text !== undefined) saveTextFile(file.name, text, file.type);
  };
  return (
    <section className={styles.manifest} aria-labelledby="manifest-title">
      <h2 id="manifest-title" className={styles.manifestTitle}>
        Committing the exports
      </h2>
      <p className={styles.muted}>
        Commit each role's file next to your code, for example under <code>docs/contexta/</code>, and point <code>AGENTS.md</code> or{' '}
        <code>CLAUDE.md</code> at it. The manifest lists the roles you are shown, with each export's source and revision, so a script can
        check whether a committed export is still current.
      </p>
      <div>
        <Button size="sm" icon={FileBraces} onClick={download} busy={exporting.submitting}>
          Download manifest (.json)
        </Button>
      </div>
      <FormError message={exporting.error?.message} />
    </section>
  );
}
