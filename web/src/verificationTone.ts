export type VerificationTone = 'success' | 'danger' | 'warning' | 'info' | 'neutral';

const outcomeTones: Readonly<Record<string, VerificationTone>> = {
  PUBLISHED: 'success',
  APPROVED: 'success',
  APPROVE: 'success',
  REWARDED: 'success',
  PASS: 'success',
  REJECTED: 'danger',
  REJECT: 'danger',
  FAIL: 'danger',
  FAILED: 'danger',
  UNAVAILABLE: 'danger',
  HUMAN_REVIEW: 'warning',
  MANUAL: 'warning',
  MANUAL_REVIEW: 'warning',
  REVIEW: 'warning',
  CHANGES_REQUESTED: 'warning',
  PENDING_REVIEW: 'warning',
  INCOMPLETE: 'warning',
  VERIFYING: 'info',
  RUNNING: 'info',
  QUEUED: 'info',
};

export function verificationTone(code?: string): VerificationTone {
  return code ? outcomeTones[code.toUpperCase()] ?? 'neutral' : 'neutral';
}

export function taskVerificationTone(status: string, reviewStatus?: string): VerificationTone {
  if (status === 'SUBMITTED') return verificationTone(reviewStatus === 'QUEUED' ? 'QUEUED' : 'HUMAN_REVIEW');
  if (status === 'HUMAN_REVIEW' && reviewStatus === 'FAILED') return verificationTone('FAILED');
  return verificationTone(status);
}
