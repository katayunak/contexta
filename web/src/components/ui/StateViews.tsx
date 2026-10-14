import { CircleAlert, Inbox, LoaderCircle, RefreshCw, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { Button } from './Button';
import styles from './StateViews.module.css';

export function LoadingState({ label }: { label: string }) {
  return (
    <div className={styles.state} role="status">
      <LoaderCircle className={styles.spinner} size={20} aria-hidden="true" />
      <p className={styles.message}>{label}</p>
    </div>
  );
}

interface ErrorStateProps {
  title: string;
  message: string;
  onRetry?: () => void;
}

export function ErrorState({ title, message, onRetry }: ErrorStateProps) {
  return (
    <div className={styles.state} role="alert">
      <span className={styles.icon} data-tone="danger">
        <CircleAlert size={20} aria-hidden="true" />
      </span>
      <h2 className={styles.title}>{title}</h2>
      <p className={styles.message}>{message}</p>
      {onRetry && (
        <Button icon={RefreshCw} onClick={onRetry}>
          Try again
        </Button>
      )}
    </div>
  );
}

interface EmptyStateProps {
  title: string;
  message: ReactNode;
  icon?: LucideIcon;
  action?: ReactNode;
  compact?: boolean;
}

export function EmptyState({ title, message, icon: Icon = Inbox, action, compact }: EmptyStateProps) {
  return (
    <div className={styles.state} data-compact={compact || undefined}>
      <span className={styles.icon}>
        <Icon size={compact ? 16 : 20} aria-hidden="true" />
      </span>
      <h2 className={styles.title}>{title}</h2>
      <p className={styles.message}>{message}</p>
      {action}
    </div>
  );
}
