import { PreReviewComponent } from '@gitroom/frontend/components/pre-review/pre-review.component';
import { Metadata } from 'next';

export const dynamic = 'force-dynamic';

export const metadata: Metadata = {
  title: 'Gomposter Pre-Review',
  description: '',
};

export default async function Index() {
  return <PreReviewComponent />;
}
