import type { ReactNode } from "react";
import { OWNER, parseSurface, type OwnerData, type SponsoredData } from "./surface";
import ownerComponents from "./owner-components.json";

function Verified({ count }: { count?: number }) {
  if (count === undefined) return null;
  return <span className="verified">{count} verified {count === 1 ? "placement" : "placements"} · 90 days</span>;
}

function SponsoredCard({ data }: { data: SponsoredData }) {
  return (
    <aside className="a2ui-card" aria-label="Sponsored placement">
      <div className="row">
        <span className="disclosure">{data.disclosure_label}</span>
        <Verified count={data.verified_badge} />
      </div>
      <h2>{data.headline}</h2>
      <p>{data.summary}</p>
      <hr />
      <a className="cta" href={data.tracked_url} rel="sponsored nofollow noopener noreferrer">
        {data.cta_label} <span aria-hidden="true">↗</span>
      </a>
    </aside>
  );
}

const reassurance = ownerComponents.find(node => node.id === "reassurance")!.text as string;

function OwnerCard({ data }: { data: OwnerData }) {
  const liability = (data.max_liability.amount_minor / 100).toLocaleString("en-US", {
    style: "currency",
    currency: data.max_liability.currency,
    minimumFractionDigits: 0,
    maximumFractionDigits: 2,
  });
  return (
    <section className="a2ui-card" aria-label="Owner approval">
      <div className="row">
        <span className="disclosure">{data.disclosure_label}</span>
        <span>From {data.maker_name}</span>
      </div>
      <h2>{data.offer_title}</h2>
      <blockquote>{data.placement_copy}</blockquote>
      <div className="terms">
        <div>Max owner liability <strong>{liability}</strong></div>
        <Verified count={data.verified_placements_90d} />
      </div>
      <hr />
      {/* A GET carries an intent to owner review. Only the signed-in owner's CSRF-protected
          confirmation on that page can change a placement. */}
      <form method="get" action={data.owner_approval_url}>
        <button name="intent" value="approve">Approve</button>
        <button name="intent" value="decline">Decline</button>
      </form>
      <p className="reassurance">{reassurance}</p>
      <a className="fallback" href={data.owner_approval_url}>Open owner review <span aria-hidden="true">↗</span></a>
    </section>
  );
}

interface Props {
  message: unknown;
  mediaType?: string;
  fallback?: ReactNode;
}

export function A2UICard({ message, mediaType, fallback = <p role="alert">Card unavailable.</p> }: Props) {
  const surface = parseSurface(message, mediaType);
  if (!surface) return <>{fallback}</>;
  return surface.catalogId === OWNER
    ? <OwnerCard data={surface.data} />
    : <SponsoredCard data={surface.data} />;
}
