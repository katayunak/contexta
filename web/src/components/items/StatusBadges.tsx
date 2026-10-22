import {
  Archive,
  CircleCheck,
  CircleQuestionMark,
  CircleX,
  GitMerge,
  GitPullRequestDraft,
  Lightbulb,
  MessageSquareWarning,
  PencilLine,
  Shield,
  ShieldAlert,
  ShieldCheck,
  TriangleAlert,
  type LucideIcon,
} from 'lucide-react';
import type { ContributionStatus, Epistemic, ItemSummary, Lifecycle, ValidationState } from '../../api/types';
import { Badge, type Tone } from '../ui/Badge';

interface StatusMeta {
  label: string;
  tone: Tone;
  icon?: LucideIcon;
  description: string;
}

// Approval status, lifecycle, certainty and validation are separate axes,
// each with its own vocabulary, so they are never collapsed into one status.

/** Status of an item in lists: official items are approved; others carry their contribution's status. */
export const statusMeta: Record<ContributionStatus, StatusMeta> = {
  approved: { label: 'Approved', tone: 'ok', icon: CircleCheck, description: 'Part of the official product context.' },
  awaiting_merge: {
    label: 'Approved, awaiting merge',
    tone: 'info',
    icon: GitMerge,
    description: "Approved by its reviewer and waiting for its group's supervisor to merge it into main. Not official context yet.",
  },
  pending_review: {
    label: 'Pending review',
    tone: 'violet',
    icon: GitPullRequestDraft,
    description: 'Submitted and waiting for its reviewer. Not official context.',
  },
  draft: { label: 'Draft', tone: 'neutral', icon: PencilLine, description: 'Saved but not submitted. Not official context.' },
  changes_requested: {
    label: 'Changes requested',
    tone: 'warn',
    icon: MessageSquareWarning,
    description: 'The reviewer asked for changes before approving.',
  },
  rejected: { label: 'Rejected', tone: 'danger', icon: CircleX, description: 'The reviewer rejected this contribution.' },
  archived: { label: 'Archived', tone: 'neutral', icon: Archive, description: 'No longer part of the product context.' },
};

export const lifecycleMeta: Record<Lifecycle, StatusMeta> = {
  active: { label: 'Active', tone: 'neutral', description: 'Describes the product today.' },
  deprecated: {
    label: 'Deprecated',
    tone: 'neutral',
    icon: Archive,
    description: 'Superseded; kept for reference and excluded from the main context.',
  },
  archived: { label: 'Archived', tone: 'neutral', icon: Archive, description: 'Removed from official context.' },
};

export const epistemicMeta: Record<Epistemic, StatusMeta> = {
  decided: { label: 'Decided', tone: 'neutral', description: 'Nothing in this item rests on open questions.' },
  assumption: {
    label: 'Assumption',
    tone: 'info',
    icon: Lightbulb,
    description: 'Rests on something that has not been confirmed.',
  },
  unresolved: {
    label: 'Unresolved',
    tone: 'danger',
    icon: CircleQuestionMark,
    description: 'Contains an open question that needs a decision.',
  },
};

export const validationMeta: Record<ValidationState, StatusMeta> = {
  validated: {
    label: 'Validated',
    tone: 'ok',
    icon: ShieldCheck,
    description: 'Covered by a QA scenario checked against the current version.',
  },
  outdated: {
    label: 'Validation outdated',
    tone: 'warn',
    icon: ShieldAlert,
    description: 'QA scenarios were checked against an older version.',
  },
  unvalidated: { label: 'Not validated', tone: 'neutral', icon: Shield, description: 'No QA scenario validates this item.' },
  not_applicable: { label: 'Not applicable', tone: 'neutral', description: 'This category is not validated by QA scenarios.' },
};

function StatusBadge({ meta }: { meta: StatusMeta }) {
  return (
    <Badge tone={meta.tone} icon={meta.icon} title={meta.description}>
      {meta.label}
    </Badge>
  );
}

/** A contribution's status. An approved contribution has been merged into main. */
export const contributionStatusMeta: Record<ContributionStatus, StatusMeta> = {
  ...statusMeta,
  approved: { label: 'Merged', tone: 'ok', icon: CircleCheck, description: 'Merged into main by the supervisor. Part of the official context.' },
};

/** Approval status of an item. */
export function ApprovalStatusBadge({ status }: { status: ContributionStatus }) {
  return <StatusBadge meta={statusMeta[status]} />;
}

/** Status of a contribution: like an item's, except that approved contributions read as merged. */
export function ContributionStatusBadge({ status }: { status: ContributionStatus }) {
  return <StatusBadge meta={contributionStatusMeta[status]} />;
}

export function LifecycleBadge({ state }: { state: Lifecycle }) {
  return <StatusBadge meta={lifecycleMeta[state]} />;
}

export function EpistemicBadge({ state }: { state: Epistemic }) {
  return <StatusBadge meta={epistemicMeta[state]} />;
}

export function ValidationBadge({ state }: { state: ValidationState }) {
  return <StatusBadge meta={validationMeta[state]} />;
}

export function StaleBadge({ count }: { count: number }) {
  return (
    <Badge tone="warn" icon={TriangleAlert} title="Depends on items that changed after it was last checked.">
      {count === 1 ? 'Stale link' : `${count} stale links`}
    </Badge>
  );
}

/** The badges that describe an item in lists: approval first, then other axes. */
export function ItemBadges({ item }: { item: ItemSummary }) {
  return (
    <>
      <ApprovalStatusBadge status={item.status} />
      {item.lifecycle === 'deprecated' && <LifecycleBadge state="deprecated" />}
      {item.epistemic !== 'decided' && <EpistemicBadge state={item.epistemic} />}
      {item.staleLinkCount > 0 && <StaleBadge count={item.staleLinkCount} />}
      {item.pendingRevisionId && (
        <Badge tone="violet" icon={GitPullRequestDraft} title="A revision of this item is in progress.">
          Revision {item.pendingRevisionId}
        </Badge>
      )}
    </>
  );
}

/** Short, comma-separated status description for screen readers. */
export function describeItemStatus(item: ItemSummary): string {
  const parts = [statusMeta[item.status].label];
  if (item.lifecycle === 'deprecated') parts.push('deprecated');
  if (item.epistemic !== 'decided') parts.push(epistemicMeta[item.epistemic].label.toLowerCase());
  if (item.staleLinkCount > 0) parts.push(item.staleLinkCount === 1 ? '1 stale link' : `${item.staleLinkCount} stale links`);
  if (item.pendingRevisionId) parts.push('revision in progress');
  return parts.join(', ');
}
