import { Sparkles } from 'lucide-react';
import { useState } from 'react';
import { apiSend, toApiError, type ApiError } from '../../api/client';
import type { AIRun, RoleInstructionsRow } from '../../api/types';
import { useShell } from '../../components/layout/shellContext';
import { Button } from '../../components/ui/Button';
import { plural } from '../../lib/labels';
import { DataNotice } from '../generated/DataNotice';
import { GenerationError } from '../generated/GenerateMainContext';
import styles from './RoleInstructions.module.css';

/**
 * Generate one role's instructions for the active main context, for the
 * role's members and its team's supervisor. The data notice says what is
 * sent where, and how large the request is, before anything is sent; the
 * generation runs on the server (onStarted gets the run). The result is a
 * draft that the team's supervisor approves.
 */
export function GenerateRoleInstructions({
  row,
  running,
  onStarted,
}: {
  row: RoleInstructionsRow;
  /** A run is running for the product. */
  running: boolean;
  onStarted: (run: AIRun) => void;
}) {
  const { product } = useShell();
  const [confirming, setConfirming] = useState(false);
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState<ApiError>();
  const g = row.generate;
  const headingId = `generate-${row.role}-notice-title`;

  const generate = async () => {
    setConfirming(false);
    setError(undefined);
    setStarting(true);
    try {
      onStarted(await apiSend<AIRun>('POST', `/api/products/${product.id}/role-instructions/${encodeURIComponent(row.role)}/drafts`));
    } catch (err) {
      setError(toApiError(err));
    } finally {
      setStarting(false);
    }
  };

  return (
    <div className={styles.generate}>
      <div className={styles.generateRow}>
        <Button
          variant="primary"
          size="sm"
          icon={Sparkles}
          onClick={() => setConfirming(true)}
          disabled={!g.allowed || running || confirming}
          busy={starting}
          aria-label={`Generate ${row.name} instructions`}
        >
          Generate
        </Button>
        {!g.allowed && !running && g.reason && <p className={styles.reason}>{g.reason}</p>}
      </div>
      {confirming && (
        <DataNotice
          title={`Before you generate the ${row.name} instructions`}
          headingId={headingId}
          provider={g.provider}
          model={g.model}
          sends={
            <>
              Contexta sends {plural(g.items ?? 0, 'approved item', 'approved items')} for the {row.name} role (what it writes in full; what it
              reads and what is linked to it as summaries), the sections of the approved main context {g.basedOn} that matter to it, and the
              rules engine's findings for it
            </>
          }
          request={g.request}
          actions={
            <>
              <Button variant="primary" size="sm" icon={Sparkles} onClick={generate}>
                Send and generate
              </Button>
              <Button size="sm" onClick={() => setConfirming(false)}>
                Cancel
              </Button>
            </>
          }
        >
          <p>
            The result is a draft. The {row.name} export uses it only once the {row.approver ?? "role's team supervisor"} approves it; until
            then it is the rules-engine role view.
          </p>
        </DataNotice>
      )}
      {error && <GenerationError error={error} />}
    </div>
  );
}
