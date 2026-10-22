import type { ReactNode } from 'react';
import type { RequestSize } from '../../api/types';
import styles from './GenerateMainContext.module.css';

const geminiTerms = 'https://ai.google.dev/gemini-api/terms';

interface DataNoticeProps {
  /** e.g. "Before you generate"; also the region's name. */
  title: string;
  headingId: string;
  provider: string;
  model?: string;
  /** What is sent, ending where it goes: "… to gemini (gemini-2.5-flash)." comes from this component. */
  sends: ReactNode;
  /** The request's size, computed by Contexta without the provider. */
  request?: RequestSize;
  /** The size is still being computed, or why it couldn't be. */
  sizePending?: boolean;
  sizeError?: string;
  /** Anything else the person should know before sending, such as what a fix keeps. */
  children?: ReactNode;
  /** The confirm and cancel buttons. */
  actions: ReactNode;
}

/**
 * The data notice shown before anything is sent to an AI provider (Generate,
 * Fix and Update): what is sent, where, how large the request is, what is
 * never sent, and the provider's terms. Nothing is sent until the person
 * confirms.
 */
export function DataNotice({ title, headingId, provider, model, sends, request, sizePending, sizeError, children, actions }: DataNoticeProps) {
  return (
    <section className={styles.notice} aria-labelledby={headingId}>
      <h4 id={headingId} className={styles.noticeTitle}>
        {title}
      </h4>
      <p>
        {sends} to <strong>{provider}</strong>
        {model ? ` (${model})` : ''}. Drafts, pending reviews, contributions awaiting merge, rejected and feature-branch work, activity,
        people's names and emails, and keys are never sent.
      </p>
      {request ? (
        <RequestSizeText request={request} />
      ) : sizePending ? (
        <p className={styles.reason} role="status">
          Measuring the request…
        </p>
      ) : sizeError ? (
        <p className={styles.reason}>The request's size couldn't be computed: {sizeError}</p>
      ) : null}
      {provider === 'gemini' ? (
        <p>
          <strong>On Gemini's unpaid tier</strong>, Google may use prompts and responses to improve its products, and human reviewers may
          read them. In the EEA, Switzerland and the UK, the paid terms apply to all use. Don't send confidential product context on the free
          tier until you have checked the{' '}
          <a href={geminiTerms} target="_blank" rel="noreferrer noopener">
            Gemini API terms
          </a>{' '}
          and your company's policy. Counting tokens sends the same content.
        </p>
      ) : provider === 'fake' ? (
        <p>
          The fake provider runs inside Contexta: nothing leaves this machine, and no model writes the text. Use it to try the approval
          workflow.
        </p>
      ) : null}
      {children}
      <div className={styles.noticeActions}>{actions}</div>
    </section>
  );
}

/** "Request: 6 items in full, 9 as summaries, 42 KB", with the items taking the largest share. */
export function RequestSizeText({ request }: { request: RequestSize }) {
  return (
    <div className={styles.size}>
      <p>
        <strong>Request:</strong> {request.text}, computed by Contexta before sending.
      </p>
      {request.largest.length > 0 && (
        <ul className={styles.largest} aria-label="Largest items in this request">
          {request.largest.map((s) => (
            <li key={s.itemId} title={s.title}>
              {s.text}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
