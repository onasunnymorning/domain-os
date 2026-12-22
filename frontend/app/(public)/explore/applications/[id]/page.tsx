import { ExploreApplication } from '@/components/explore/ExploreApplication';

/** The segment as text. A segment that is not valid percent-encoding is used as it came. */
function segment(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

export default async function ExploreApplicationPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <ExploreApplication id={segment(id)} />;
}
