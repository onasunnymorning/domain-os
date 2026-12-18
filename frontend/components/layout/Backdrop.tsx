/**
 * The atmospheric backdrop behind every page: a sky photograph per theme with
 * a veil of the page surface over it. Purely decorative, so it is hidden from
 * assistive technology and never takes pointer events.
 *
 * Which photograph shows, and the veil's strength, are the `--backdrop-image`
 * and `--backdrop-veil` tokens in app/globals.css, so the theme class on
 * <html> picks the image with no script and no flash on load.
 */
export function Backdrop() {
  return (
    <div className="app-backdrop" aria-hidden="true" data-testid="app-backdrop">
      <div className="app-backdrop__image" />
      <div className="app-backdrop__veil" />
    </div>
  );
}
