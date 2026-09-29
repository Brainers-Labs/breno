import { redirect } from 'next/navigation';

// Actions and their approvals live in one place now (ADR-013).
export default function ActionsPage() {
  redirect('/approvals?tab=actions');
}
