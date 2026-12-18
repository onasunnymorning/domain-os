interface ViewNotBuiltProps {
  title: string;
  /** What the view will show once it exists. */
  children: React.ReactNode;
}

/**
 * Stands in for an operator view that has a place in the navigation but no
 * page yet. It says so plainly; it is removed as each view is built.
 */
export function ViewNotBuilt({ title, children }: ViewNotBuiltProps) {
  return (
    <div className="flex max-w-xl flex-col gap-3 pt-2">
      <h1 className="text-headline-md">{title}</h1>
      <p className="text-body-md text-muted-foreground">{children}</p>
      <p className="font-mono text-mono-sm uppercase text-warning">Not built yet</p>
    </div>
  );
}
