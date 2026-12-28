import { apiClient } from './client';
import type {
  HostCountResponse,
  HostDetail,
  HostListParams,
  HostListResponse,
  HostNameListParams,
  HostNameListResponse,
  HostNameUsage,
  HostUsage,
} from '@/lib/types/host';

export async function getHosts(params?: HostListParams): Promise<HostListResponse> {
  const { data } = await apiClient.get('/hosts', { params });
  return data;
}

export async function getHostCount(params?: HostListParams): Promise<HostCountResponse> {
  const { data } = await apiClient.get('/hosts/count', { params });
  return data;
}

export async function getHost(roid: string): Promise<HostDetail> {
  const { data } = await apiClient.get(`/hosts/${encodeURIComponent(roid)}`);
  return data;
}

export async function getHostUsage(roid: string): Promise<HostUsage> {
  const { data } = await apiClient.get(`/hosts/${encodeURIComponent(roid)}/usage`);
  return data;
}

export async function getHostNames(params?: HostNameListParams): Promise<HostNameListResponse> {
  const { data } = await apiClient.get('/hosts/names', { params });
  return data;
}

/** The figures kept for one host name; a 404 when none are. */
export async function getHostName(name: string): Promise<HostNameUsage> {
  const { data } = await apiClient.get(`/hosts/names/${encodeURIComponent(name)}`);
  return data;
}
