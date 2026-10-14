import { Compass } from 'lucide-react';
import { Link } from 'react-router';
import { EmptyState } from '../components/ui/StateViews';

export function NotFoundPage() {
  return (
    <EmptyState
      icon={Compass}
      title="Page not found"
      message="This page doesn't exist."
      action={<Link to="/">Go to the overview</Link>}
    />
  );
}
