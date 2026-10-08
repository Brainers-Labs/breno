import { ButtonLink } from "@/components/ui/button";

export default function NotFound() {
  return (
    <div className="flex min-h-screen items-center bg-canvas">
      <div className="container-page">
        <p className="eyebrow">404</p>
        <h1 className="mt-6 font-display text-display-lg font-semibold text-ink">
          That page isn&rsquo;t here.
        </h1>
        <p className="mt-5 max-w-measure text-lede text-muted">
          The link may be out of date, or the page may have moved.
        </p>
        <div className="mt-9">
          <ButtonLink href="/" size="lg">
            Back to Breno
          </ButtonLink>
        </div>
      </div>
    </div>
  );
}
