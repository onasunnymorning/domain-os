"use client";

import { useParams, useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import Link from "next/link";
import { useDomain, useDomainQuote } from "@/lib/hooks/useDomains";
import { formatDistanceToNow } from "date-fns";
import type { DomainDetail } from "@/lib/types/domain";
import { HelpCircle, Server, Repeat, RefreshCcw } from "lucide-react";
import { useMemo, useState } from "react";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Tooltip, TooltipTrigger, TooltipContent, TooltipProvider } from "@/components/ui/tooltip";
import { STATUS_LABELS, STATUS_DESCRIPTIONS, RGP_LABELS, RGP_DESCRIPTIONS } from "@/lib/constants/domainStatus";
import { DomainLifecycleWidget } from "@/components/domains/DomainLifecycleWidget";
import { DomainStatusWidget } from "@/components/domains/DomainStatusWidget";
import { DnsLookupModal } from "@/components/domains/DnsLookupModal";
import { DomainEventsWidget } from "@/components/domains/DomainEventsWidget";
import { DomainSettingsControls } from "@/components/domains/DomainSettingsControls";
import { PriceChecker } from "@/components/domains/PriceChecker";
import { CopyButton } from "@/components/ui/copy-button";
import { ArchivedDomainView } from "@/components/domains/ArchivedDomainView";
import { useTombstonesByName } from "@/lib/hooks/useTombstones";


function formatUTCString(d: Date) {
  // Example: 2025-10-29 14:32 UTC
  const yyyy = d.getUTCFullYear();
  const mm = String(d.getUTCMonth() + 1).padStart(2, "0");
  const dd = String(d.getUTCDate()).padStart(2, "0");
  const hh = String(d.getUTCHours()).padStart(2, "0");
  const min = String(d.getUTCMinutes()).padStart(2, "0");
  return `${yyyy}-${mm}-${dd} ${hh}:${min} UTC`;
}

function formatLocalString(d: Date) {
  // Example: 2025-10-29 16:32 (local)
  const yyyy = d.getFullYear();
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const dd = String(d.getDate()).padStart(2, "0");
  const hh = String(d.getHours()).padStart(2, "0");
  const min = String(d.getMinutes()).padStart(2, "0");
  return `${yyyy}-${mm}-${dd} ${hh}:${min}`;
}

function RelDate({ value }: { value?: string }) {
  if (!value) return <span className="text-muted-foreground">-</span>;
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return <span className="text-muted-foreground">-</span>;
  const abs = formatUTCString(d);
  const local = formatLocalString(d);
  const rel = formatDistanceToNow(d, { addSuffix: true });
  return (
    <span title={d.toISOString()} className="inline-flex flex-col leading-tight">
      <span className="font-inherit">
        {abs}
        <span className="ml-2 text-xs text-muted-foreground">({local} local)</span>
      </span>
      <span className="text-xs text-muted-foreground font-normal">{rel}</span>
    </span>
  );
}

export default function DomainDetailPage() {
  const params = useParams<{ name: string }>();
  const router = useRouter();
  const name = decodeURIComponent(params.name || "");
  const { data, isLoading, error } = useDomain(name, !!name);
  const [showRawHosts, setShowRawHosts] = useState(false);
  const domain = (data || {}) as DomainDetail;

  // When domain is not found, check for tombstones (archived incarnations)
  const is404 = !!error && (error as any)?.response?.status === 404;
  const domainNotFound = !isLoading && (!!error || !data);
  const { data: tombstones, isLoading: isTombstonesLoading } = useTombstonesByName(
    name,
    domainNotFound
  );

  const renewalQuoteReq = useMemo(() => {
    if (!domain?.Name || !domain?.ClID) return null;
    return {
      DomainName: domain.Name,
      TransactionType: "renewal",
      Currency: "USD",
      Years: 1,
      ClID: domain.ClID,
    };
  }, [domain?.Name, domain?.ClID]);

  const { data: renewalQuote, isLoading: isQuoteLoading } = useDomainQuote(renewalQuoteReq);

  // When the domain last moved to another registrar; Go's zero time (year 1)
  // means it never has.
  const transferredAt = useMemo(() => {
    if (!domain?.TransferredAt) return null;
    const d = new Date(domain.TransferredAt);
    return Number.isFinite(d.getTime()) && d.getUTCFullYear() > 1 ? d : null;
  }, [domain?.TransferredAt]);

  const activeRGPLabels = useMemo(() => {
    const r: any = domain?.RGPStatus || {};
    const inFuture = (v?: string) => {
      if (!v) return false;
      const t = new Date(v).getTime();
      return Number.isFinite(t) && t > Date.now();
    };
    const labels: string[] = [];
    if (inFuture(r.addPeriodEnd)) labels.push(RGP_LABELS.addPeriodEnd);
    if (inFuture(r.autoRenewPeriodEnd)) labels.push(RGP_LABELS.autoRenewPeriodEnd);
    if (inFuture(r.renewPeriodEnd)) labels.push(RGP_LABELS.renewPeriodEnd);
    if (inFuture(r.transferPeriodEnd)) labels.push(RGP_LABELS.transferPeriodEnd);
    if (inFuture(r.transferLockPeriodEnd)) labels.push(RGP_LABELS.transferLockPeriodEnd);
    if (inFuture(r.redemptionPeriodEnd)) labels.push(RGP_LABELS.redemptionPeriodEnd);
    if (inFuture(r.purgeDate)) labels.push(RGP_LABELS.purgeDate);
    if (inFuture(r.pendingRestoreEnd)) labels.push(RGP_LABELS.pendingRestoreEnd);
    return labels;
  }, [domain?.RGPStatus]);

  return (
    <DashboardLayout>
      <div className="space-y-6">
        <div className="flex items-center justify-between">
          <div>
            <div className="flex items-center gap-3">
              <h1 className="text-3xl font-bold tracking-tight font-mono">{name || "Domain"}</h1>
              {name && (
                <CopyButton
                  value={name}
                  className="h-8 w-8"
                  aria-label="Copy domain name"
                  tooltip="Copy domain name"
                />
              )}
            </div>
            <div className="mt-2 flex items-center gap-2">
              {isLoading ? (
                <Skeleton className="h-5 w-32" />
              ) : (
                <>
                  {renewalQuote && (
                    <PriceChecker
                      domain={domain}
                      trigger={
                        <Badge 
                          variant="secondary" 
                          className="cursor-pointer hover:bg-muted font-medium bg-warning/10 text-warning border-warning/30 transition-colors"
                          title="Click to check pricing"
                        >
                          Will renew at: {new Intl.NumberFormat('en-US', { style: 'currency', currency: renewalQuote.Price?.currency || 'USD' }).format((renewalQuote.Price?.amount || 0) / 100)}
                        </Badge>
                      }
                    />
                  )}
                  {domain?.ClID ? (
                    <Link href={`/registrars/${encodeURIComponent(domain.ClID)}`} title="Current registrar" aria-label="Current registrar">
                      <Badge variant="outline" className="cursor-pointer hover:bg-muted">{domain.ClID}</Badge>
                    </Link>
                  ) : (
                    <span className="text-sm text-muted-foreground">-</span>
                  )}
                  {domain?.CrRr && domain.CrRr !== domain.ClID && (
                    <div className="flex items-center">
                      <span className="text-muted-foreground text-sm mx-2">←</span>
                      <Link href={`/registrars/${encodeURIComponent(domain.CrRr)}`} title="Created at registrar" aria-label="Created at registrar">
                        <Badge variant="secondary" className="cursor-pointer opacity-80 hover:opacity-100 transition-opacity">{domain.CrRr}</Badge>
                      </Link>
                    </div>
                  )}
                </>
              )}
            </div>
          </div>
          <div className="flex items-center gap-2">
            {!isLoading && !error && domain && (
              <DomainSettingsControls domain={domain} />
            )}
            <Button
              variant="outline"
              onClick={() => {
                if (typeof window !== "undefined" && window.history.length > 1) {
                  router.back();
                } else {
                  router.push("/domains");
                }
              }}
              aria-label="Back to results"
              title="Return to your results (preserves filters)"
            >
              Back to results
            </Button>
            <Button asChild aria-label="All Domains" title="Go to all domains">
              <Link href="/domains">All Domains</Link>
            </Button>
          </div>
        </div>

        {/* Lifecycle container */}
        {!isLoading && !error && domain && (
          <div>
            <DomainLifecycleWidget domain={domain} />
          </div>
        )}

        {/* Domain Events / Activity History */}
        {!isLoading && !error && domain && (
          <DomainEventsWidget domainName={domain.Name} />
        )}

        {/* Status & Grace Periods */}
        {!isLoading && !error && domain && (
          <Card>
            <CardContent className="grid gap-6 sm:grid-cols-2">
              <div>
                <div className="text-xs text-muted-foreground mb-2">
                  Status
                </div>
                <div className="mt-2">
                  <DomainStatusWidget status={domain.Status} domainName={domain.Name} />
                </div>
              </div>
              <div>
                <div className="text-xs text-muted-foreground mb-2">
                  <div className="flex items-center gap-1">
                    Nameservers
                  </div>
                </div>
                <div className="flex items-center gap-2 mb-4 mt-2">
                  <DnsLookupModal 
                    domainName={domain.Name} 
                    trigger={
                      <Button variant="default" size="sm" className="h-[34px]">
                        DNS Lookup
                      </Button>
                    } 
                  />
                  <Button asChild variant="default" size="sm" className="h-[34px]">
                    <Link href={`/dnssec?domain=${encodeURIComponent(domain.Name)}`} target="_blank" rel="noopener noreferrer">
                      DNSSEC
                    </Link>
                  </Button>
                  <Button asChild variant="outline" size="sm" className="h-[34px]" title="Open dnsviz.net analysis in new tab">
                    <a href={`https://dnsviz.net/d/${encodeURIComponent(domain.Name)}/dnssec/`} target="_blank" rel="noopener noreferrer">
                      DNSVIZ
                    </a>
                  </Button>
                </div>
                {!domain.Hosts || domain.Hosts.length === 0 ? (
                  <div className="text-muted-foreground text-sm">No hosts associated</div>
                ) : (
                  <div className="rounded-md border overflow-hidden relative">
                    <button
                      onClick={() => setShowRawHosts(!showRawHosts)}
                      className="absolute top-2 right-2 p-1.5 z-10 text-muted-foreground hover:text-foreground bg-background/50 hover:bg-background rounded-md transition-colors"
                      title={showRawHosts ? "Show Table" : "Show Array"}
                    >
                      <Repeat className="w-4 h-4" />
                    </button>
                    {showRawHosts ? (
                      <div className="bg-muted text-xs p-4 pt-10 overflow-x-auto group min-h-[120px] relative">
                        <CopyButton
                          value={JSON.stringify(domain.Hosts!.map(h => h.Name), null, 2)}
                          variant="none"
                          className="absolute top-2 right-10 p-1.5 z-10 text-muted-foreground hover:text-foreground bg-background/50 hover:bg-background rounded-md transition-colors opacity-0 group-hover:opacity-100"
                          tooltip="Copy JSON array"
                          iconClassName="h-4 w-4"
                        />
                        <pre><code>{JSON.stringify(domain.Hosts!.map(h => h.Name), null, 2)}</code></pre>
                      </div>
                    ) : (
                      <div className="overflow-x-auto">
                        <table className="w-full text-sm">
                          <thead className="bg-muted/50 border-b">
                            <tr>
                              <th className="text-left p-2 font-medium">Host</th>
                              <th className="text-left p-2 font-medium">Addresses</th>
                              <th className="text-left p-2 font-medium">In-bailiwick</th>
                              <th className="text-left p-2 pr-10 font-medium">Status</th>
                            </tr>
                          </thead>
                          <tbody className="divide-y">
                            {domain.Hosts!.map((h) => (
                              <tr key={h.Name} className="hover:bg-muted/30">
                                <td className="p-2 font-medium flex items-center gap-1">
                                  <Server className="h-4 w-4 text-muted-foreground" />{' '}
                                  {h.RoID ? (
                                    <Link href={`/hosts/${encodeURIComponent(h.RoID)}`} className="hover:text-primary hover:underline">
                                      {h.Name}
                                    </Link>
                                  ) : (
                                    h.Name
                                  )}
                                </td>
                                <td className="p-2">{h.Addresses?.length ?? 0}</td>
                                <td className="p-2">{h.InBailiwick ? 'Yes' : 'No'}</td>
                                <td className="p-2">
                                  <div className="flex gap-1 flex-wrap">
                                    <TooltipProvider delayDuration={150}>
                                      {(() => {
                                        const s: any = h.Status || {};
                                        const entries = Object.entries(s).filter(([, v]) => Boolean(v));
                                        if (entries.length === 0) return <span className="text-muted-foreground">-</span>;
                                        return entries.map(([k]) => {
                                          const label = STATUS_LABELS[k] || (k === 'OK' ? 'OK' : k.replace(/([a-z])([A-Z])/g, '$1 $2'));
                                          const desc = STATUS_DESCRIPTIONS[k] || label;
                                          return (
                                            <Tooltip key={k}>
                                              <TooltipTrigger asChild>
                                                <Badge variant="outline" className="text-xs cursor-help">
                                                  {label}
                                                </Badge>
                                              </TooltipTrigger>
                                              <TooltipContent side="top" align="center" className="max-w-xs text-xs">
                                                <div className="font-semibold">{label}</div>
                                                <div className="text-muted-foreground">{desc}</div>
                                              </TooltipContent>
                                            </Tooltip>
                                          );
                                        });
                                      })()}
                                    </TooltipProvider>
                                  </div>
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}
                  </div>
                )}
              </div>
            </CardContent>
          </Card>
        )}




        {/* Overview */}
        <Card>
          <CardHeader>
            <CardTitle>Overview</CardTitle>
            <CardDescription>Basic information about this domain</CardDescription>
          </CardHeader>
          <CardContent>
            {isLoading && (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                <Skeleton className="h-6 w-48" />
                <Skeleton className="h-6 w-32" />
                <Skeleton className="h-6 w-40" />
                <Skeleton className="h-6 w-56" />
              </div>
            )}

            {error && !is404 && (
              <div className="text-destructive">Failed to load domain: {(error as any)?.message || "Unknown error"}</div>
            )}

            {!isLoading && !error && domain && (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
                <div className="space-y-1">
                  <div className="text-xs text-muted-foreground">Domain</div>
                  <div className="font-medium flex items-center gap-2 font-mono">
                    {domain.Name}
                    {domain.UName && domain.UName !== domain.Name && (
                      <Badge variant="secondary" title="IDN Unicode label">{domain.UName}</Badge>
                    )}
                  </div>
                </div>
                <div className="space-y-1">
                  <div className="text-xs text-muted-foreground">TLD</div>
                  <div className="font-medium">
                    {domain.TLDName ? (
                      <Link href={`/tlds/${encodeURIComponent(domain.TLDName)}`} title={`View TLD ${domain.TLDName}`} aria-label={`View TLD ${domain.TLDName}`} className="hover:underline">
                        {domain.TLDName}
                      </Link>
                    ) : (
                      <span className="text-muted-foreground">-</span>
                    )}
                  </div>
                </div>
                <div className="space-y-1">
                  <div className="text-xs text-muted-foreground">Registrar</div>
                  <div className="font-medium">
                    {domain.ClID ? (
                      <Link href={`/registrars/${encodeURIComponent(domain.ClID)}`} title={`View registrar ${domain.ClID}`} aria-label={`View registrar ${domain.ClID}`}>
                        <Badge variant="outline">{domain.ClID}</Badge>
                      </Link>
                    ) : (
                      <span className="text-muted-foreground">-</span>
                    )}
                  </div>
                </div>
                <div className="space-y-1">
                  <div className="text-xs text-muted-foreground">RoID</div>
                  <div className="font-medium font-mono text-sm">{domain.RoID || '-'}</div>
                </div>
                <div className="space-y-1">
                  <div className="text-xs text-muted-foreground">
                    {domain.CreatedAt ? (
                      <>
                        Created{" "}
                        <span className="text-xs text-muted-foreground">
                          {formatDistanceToNow(new Date(domain.CreatedAt), { addSuffix: true })}
                        </span>
                      </>
                    ) : (
                      <>Created</>
                    )}
                  </div>
                  <div className="font-medium">
                    {domain.CreatedAt ? (
                      (() => {
                        const d = new Date(domain.CreatedAt!);
                        return (
                          <span title={d.toISOString()}>
                            {formatUTCString(d)}
                            <span className="ml-2 text-xs text-muted-foreground">({formatLocalString(d)} local)</span>
                          </span>
                        );
                      })()
                    ) : (
                      <span className="text-muted-foreground">-</span>
                    )}
                  </div>
                </div>
                <div className="space-y-1">
                  <div className="text-xs text-muted-foreground">
                    {domain.UpdatedAt ? (
                      <>
                        Updated{" "}
                        <span className="text-xs text-muted-foreground">
                          {formatDistanceToNow(new Date(domain.UpdatedAt), { addSuffix: true })}
                        </span>
                      </>
                    ) : (
                      <>Updated</>
                    )}
                  </div>
                  <div className="font-medium">
                    {domain.UpdatedAt ? (
                      (() => {
                        const d = new Date(domain.UpdatedAt!);
                        return (
                          <span title={d.toISOString()}>
                            {formatUTCString(d)}
                            <span className="ml-2 text-xs text-muted-foreground">({formatLocalString(d)} local)</span>
                          </span>
                        );
                      })()
                    ) : (
                      <span className="text-muted-foreground">-</span>
                    )}
                  </div>
                </div>
                {transferredAt && (
                  <div className="space-y-1">
                    <div className="text-xs text-muted-foreground">
                      Transferred{" "}
                      <span className="text-xs text-muted-foreground">
                        {formatDistanceToNow(transferredAt, { addSuffix: true })}
                      </span>
                    </div>
                    <div className="font-medium">
                      <span title={transferredAt.toISOString()}>
                        {formatUTCString(transferredAt)}
                        <span className="ml-2 text-xs text-muted-foreground">({formatLocalString(transferredAt)} local)</span>
                      </span>
                    </div>
                  </div>
                )}
                <div className="space-y-1">
                  <div className="text-xs text-muted-foreground">
                    {domain.ExpiryDate ? (
                      <>
                        Expires{" "}
                        <span className="text-xs text-muted-foreground">
                          {formatDistanceToNow(new Date(domain.ExpiryDate), { addSuffix: true })}
                        </span>
                      </>
                    ) : (
                      <>Expires</>
                    )}
                  </div>
                  <div className="font-medium">
                    {domain.ExpiryDate ? (
                      (() => {
                        const d = new Date(domain.ExpiryDate!);
                        return (
                          <span title={d.toISOString()}>
                            {formatUTCString(d)}
                            <span className="ml-2 text-xs text-muted-foreground">({formatLocalString(d)} local)</span>
                          </span>
                        );
                      })()
                    ) : (
                      <span className="text-muted-foreground">-</span>
                    )}
                  </div>
                </div>
              </div>
            )}

            {!isLoading && domainNotFound && !isTombstonesLoading && (!tombstones || tombstones.length === 0) && (
              <div className="text-muted-foreground">No domain currently exists with the name <span className="font-mono font-medium">{name}</span>.</div>
            )}

            {!isLoading && domainNotFound && isTombstonesLoading && (
              <div className="text-muted-foreground text-sm">Checking archive…</div>
            )}

            {!isLoading && domainNotFound && tombstones && tombstones.length > 0 && (
              <ArchivedDomainView tombstones={tombstones} domainName={name} />
            )}
          </CardContent>
        </Card>

        {/* Auth & Contacts */}
        {!isLoading && !error && domain && (
          <Card>
            <CardHeader>
              <CardTitle>Contacts & Access</CardTitle>
              <CardDescription>Transfer code and contact handles</CardDescription>
            </CardHeader>
            <CardContent className="grid gap-6 sm:grid-cols-2">
              <div className="space-y-1">
                <div className="text-xs text-muted-foreground">Transfer code (AuthInfo)</div>
                {/* RFC 9154: the registry keeps only a hash of the code and never returns it.
                    It shows only whether one is set; see /docs/domain-transfers. */}
                <div className="flex items-center gap-2">
                  <Badge variant={domain.AuthInfoSet ? 'default' : 'outline'} aria-label="Transfer code status">
                    {domain.AuthInfoSet ? 'Set' : 'Not set'}
                  </Badge>
                  <Link href="/docs/domain-transfers" className="text-xs text-muted-foreground underline-offset-2 hover:underline">
                    How transfer codes work
                  </Link>
                </div>
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <div className="text-xs text-muted-foreground">Registrant</div>
                  <div className="font-medium"><ContactHandle id={domain.RegistrantID} /></div>
                </div>
                <div>
                  <div className="text-xs text-muted-foreground">Admin</div>
                  <div className="font-medium"><ContactHandle id={domain.AdminID} /></div>
                </div>
                <div>
                  <div className="text-xs text-muted-foreground">Tech</div>
                  <div className="font-medium"><ContactHandle id={domain.TechID} /></div>
                </div>
                <div>
                  <div className="text-xs text-muted-foreground">Billing</div>
                  <div className="font-medium"><ContactHandle id={domain.BillingID} /></div>
                </div>
              </div>
            </CardContent>
          </Card>
        )}

        {/* Registrars & Flags */}
        {!isLoading && !error && domain && (
          <Card>
            <CardHeader>
              <CardTitle>Registry Metadata</CardTitle>
              <CardDescription>Registrar actions and domain flags</CardDescription>
            </CardHeader>
            <CardContent className="grid gap-6 sm:grid-cols-3">
              <div>
                <div className="text-xs text-muted-foreground">Create Registrar</div>
                <div className="font-medium font-mono text-sm">{domain.CrRr || '-'}</div>
              </div>
              <div>
                <div className="text-xs text-muted-foreground">Update Registrar</div>
                <div className="font-medium font-mono text-sm">{domain.UpRr || '-'}</div>
              </div>
              <div>
                <div className="text-xs text-muted-foreground">Drop-catch</div>
                <div className="font-medium">{domain.DropCatch ? 'Yes' : 'No'}</div>
              </div>
              <div>
                <div className="text-xs text-muted-foreground">Renewed years</div>
                <div className="font-medium">{typeof domain.RenewedYears === 'number' ? domain.RenewedYears : '-'}</div>
              </div>
              <div className="col-span-2">
                <div className="text-xs text-muted-foreground">Fixed Renewal Price</div>
                {domain.GrandFathering ? (
                  <div className="flex flex-wrap items-center gap-2 mt-1">
                    <Badge variant="secondary">{domain.GrandFathering.Amount} {domain.GrandFathering.Currency}</Badge>
                    <Badge variant="outline">
                      {domain.GrandFathering.ExpiryCondition === 'transfer' ? 'Valid until transferred' :
                       domain.GrandFathering.ExpiryCondition === 'delete' ? 'Valid until deleted' :
                       domain.GrandFathering.ExpiryCondition === 'date' ? 'Valid until date' :
                       domain.GrandFathering.ExpiryCondition || 'n/a'}
                    </Badge>
                    <span className="text-sm text-muted-foreground">
                      {domain.GrandFathering.VoidDate ? `voids ${formatDistanceToNow(new Date(domain.GrandFathering.VoidDate), { addSuffix: true })}` : 'no void date'}
                    </span>
                  </div>
                ) : (
                  <span className="text-muted-foreground">-</span>
                )}
              </div>
            </CardContent>
          </Card>
        )}

      </div>
    </DashboardLayout>
  );
}

/** A contact a domain names, linked to that contact's page. */
function ContactHandle({ id }: { id?: string }) {
  if (!id) return <Badge variant="outline">-</Badge>;
  return (
    <Link href={`/contacts/${encodeURIComponent(id)}`} title={`View contact ${id}`}>
      <Badge variant="outline" className="hover:border-primary hover:text-primary">{id}</Badge>
    </Link>
  );
}
