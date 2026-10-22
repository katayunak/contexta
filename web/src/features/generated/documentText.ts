import type {
  ActiveVersion,
  Approval,
  DraftKind,
  DraftLabel,
  DraftStatus,
  Freshness,
  MissingApprover,
  OpenDraft,
  RevisionKind,
  RoleInstructionsRow,
  RoleStatus,
  SectionChange,
  WarningKind,
} from '../../api/types';
import type { Tone } from '../../components/ui/Badge';

/** Says how AI documents change: their status by itself, their content only when someone generates. */
export const aiDocumentCopy = 'Status updates automatically when context changes. Generate a new version when needed.';

/** Shown wherever approvals are given or listed, until Contexta has sign-in. */
export const identityNote =
  "Approvals are recorded for the person selected in Acting as. Without sign-in, Contexta can't verify that two different people approved.";

export const draftKindLabel: Record<DraftKind, string> = {
  main_context: 'Main-context draft',
  role_instructions: 'Role-instructions draft',
};

/** What people see for a draft (section 4 of docs/05-one-draft-teams-role-scope.md). */
export const draftLabelText: Record<DraftLabel, string> = {
  active: 'Active',
  superseded: 'Superseded',
  waiting_for_approval: 'Waiting for approval',
  draft_outdated: 'Draft outdated',
  rejected: 'Rejected',
  current: 'Current',
  outdated: 'Outdated',
};

export const draftLabelTone: Record<DraftLabel, Tone> = {
  active: 'ok',
  superseded: 'neutral',
  waiting_for_approval: 'info',
  draft_outdated: 'warn',
  rejected: 'danger',
  current: 'ok',
  outdated: 'warn',
};

export const draftStatusLabel: Record<DraftStatus, string> = {
  ready: 'Ready',
  approved: 'Approved',
  rejected: 'Rejected',
};

export const sectionChangeLabel: Record<SectionChange, string> = {
  new: 'New',
  changed: 'Changed',
  unchanged: 'Unchanged',
};

export const sectionChangeTone: Record<SectionChange, Tone> = {
  new: 'accent',
  changed: 'warn',
  unchanged: 'neutral',
};

export const warningKindLabel: Record<WarningKind, string> = {
  uncited_item: 'Uncited item',
  unsupported_number: 'Unsupported number',
  unsupported_code: 'Unsupported code',
  conflict_side: 'Takes a side in a conflict',
  out_of_scope_citation: 'Out-of-scope citation',
};

/** Approvals a document needs: the main context's are the Product Manager's and the supervisor's. */
export const requiredApprovals = 2;

/** Approvals a draft needs: two for the main context, one (the team's supervisor) for role instructions. */
export function approvalsNeeded(kind: DraftKind): number {
  return kind === 'main_context' ? requiredApprovals : 1;
}

/** One role's instructions as people see them (section 4 of docs/05-one-draft-teams-role-scope.md). */
export const roleStatusText: Record<RoleStatus, string> = {
  none: 'None',
  no_context: 'No approved context',
  new_main_context: 'New main context: Generate',
  waiting_for_approval: 'Waiting for approval',
  approved_current: 'Approved · current',
  approved_outdated: 'Approved · outdated',
};

export const roleStatusTone: Record<RoleStatus, Tone> = {
  none: 'neutral',
  no_context: 'neutral',
  new_main_context: 'info',
  waiting_for_approval: 'info',
  approved_current: 'ok',
  approved_outdated: 'warn',
};

/** The detail after a role's label: who approves the waiting draft, or what the export is. */
export function roleStatusDetail(r: RoleInstructionsRow): string {
  switch (r.status) {
    case 'none':
      return '(rules-engine view)';
    case 'waiting_for_approval':
      return `by the ${r.approver ?? "role's team supervisor"}, ${r.draft} revision ${r.revision}`;
    case 'approved_current':
      return `${r.draft}${r.revision && r.revision > 1 ? ` revision ${r.revision}` : ''}`;
    case 'approved_outdated':
      return `${r.approved}, built from ${r.builtFrom}`;
    default:
      return '';
  }
}

export const revisionKindLabel: Record<RevisionKind, string> = {
  generated: 'Generated',
  fix: 'Fixed',
  update: 'Updated',
};

/** The document's label: "Active · current", "Active · outdated" or "None". */
export function documentLabel(active: ActiveVersion | null | undefined): { text: string; tone: Tone } {
  if (!active) return { text: 'None', tone: 'neutral' };
  return active.freshness.current ? { text: 'Active · current', tone: 'ok' } : { text: 'Active · outdated', tone: 'warn' };
}

export function freshnessText(f: Freshness): string {
  return f.current ? 'Current' : 'Outdated';
}

function person(m: MissingApprover): string {
  return m.person ? `${m.person.name} (${m.asLabel})` : m.asLabel;
}

/** "1 of 2: Maya Chen approved as Product Manager; waiting for Marcus Lee (Engineering Manager)". */
export function approvalProgress(approvals: Approval[], missing: MissingApprover[]): string {
  const parts = approvals.map((a) => `${a.person.name} approved as ${a.asLabel}`);
  if (missing.length > 0) parts.push(`waiting for ${missing.map(person).join(' and ')}`);
  return `${approvals.length} of ${requiredApprovals}: ${parts.join('; ')}`;
}

/** The detail after an open draft's label: approvals, or the outdated reasons. */
export function openDraftDetail(d: OpenDraft): string {
  switch (d.label) {
    case 'waiting_for_approval':
      return approvalProgress(d.approvals, d.missing);
    case 'draft_outdated':
      return d.freshness.reasons.join('; ');
    default:
      return '';
  }
}

/** "Maya Chen (Product Manager) and Marcus Lee (Engineering Manager)". */
export function approverNames(approvals: Approval[]): string {
  return approvals.map((a) => `${a.person.name} (${a.asLabel})`).join(' and ');
}

/** A heading for each kind of generation failure; the server's message explains it. */
export const aiErrorTitle: Record<string, string> = {
  ai_disabled: 'AI generation is off',
  ai_misconfigured: "The AI provider refused Contexta's configuration",
  ai_unavailable: 'The AI provider is unavailable',
  ai_rate_limited: 'Too many requests to the AI provider',
  ai_quota_exhausted: "The AI provider's quota is used up",
  ai_input_too_large: 'Too much approved context for the model',
  ai_timeout: 'The AI provider did not answer in time',
  ai_blocked: "Blocked by the AI provider's safety filters",
  ai_output_truncated: 'The answer was cut off',
  ai_output_invalid: "The answer failed Contexta's checks",
};
