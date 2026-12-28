"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getHost, getHostCount, getHostName, getHostNames, getHosts, getHostUsage } from "@/lib/api/hosts";
import type { HostListParams, HostNameListParams } from "@/lib/types/host";

export function useHosts(params?: HostListParams, options?: { keepPrevious?: boolean; enabled?: boolean }) {
  return useQuery({
    queryKey: ["hosts", params],
    queryFn: () => getHosts(params),
    enabled: options?.enabled ?? true,
    // A paged list keeps the page on screen until the next one arrives.
    placeholderData: options?.keepPrevious ? keepPreviousData : undefined,
  });
}

/** How many hosts the filters match. The list works without it, so it is not retried. */
export function useHostCount(params?: HostListParams, enabled = true) {
  return useQuery({
    queryKey: ["hosts", "count", params],
    queryFn: () => getHostCount(params),
    enabled,
    retry: false,
  });
}

export function useHost(roid: string) {
  return useQuery({
    queryKey: ["host", roid],
    queryFn: () => getHost(roid),
    enabled: !!roid,
  });
}

/** Where a host is used: domains, open launch applications, and hosts of the same name. */
export function useHostUsage(roid: string) {
  return useQuery({
    queryKey: ["host", roid, "usage"],
    queryFn: () => getHostUsage(roid),
    enabled: !!roid,
  });
}

/** The names hosts carry, with how many registrars hold each and how many domains use it. */
export function useHostNames(params?: HostNameListParams, options?: { keepPrevious?: boolean }) {
  return useQuery({
    queryKey: ["hosts", "names", params],
    queryFn: () => getHostNames(params),
    placeholderData: options?.keepPrevious ? keepPreviousData : undefined,
  });
}

/**
 * The figures kept for one host name. A name made since the last count has
 * none (a 404), which is an answer and not a failure, so it is not retried.
 */
export function useHostName(name: string, enabled = true) {
  return useQuery({
    queryKey: ["hosts", "names", "one", name],
    queryFn: () => getHostName(name),
    enabled: enabled && !!name,
    retry: false,
  });
}
