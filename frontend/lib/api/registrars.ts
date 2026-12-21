/**
 * Registrar API Client
 * Functions for interacting with IANA and System Registrar endpoints
 */

import { apiClient } from './client';
import { referenceApi, type ReferenceSourceRefresh } from './reference';
import {
  IANARegistrar,
  IANARegistrarListParams,
  IANARegistrarListResponse,
  IANARegistrarCountResponse,
  Registrar,
  RegistrarConnection,
  ProvisionRegistrarRequest,
  ProvisionedRegistrar,
  RegistrarListItem,
  RegistrarListParams,
  RegistrarListResponse,
  RegistrarCountResponse,
  RegistrarTerminationCase,
  SetTerminationDestinationRequest,
} from "@/lib/types/registrar";

// =============================================================================
// IANA Registrar API Functions
// =============================================================================

/**
 * List IANA Registrars
 * GET /ianaregistrars
 */
export async function getIANARegistrars(
  params?: IANARegistrarListParams
): Promise<IANARegistrarListResponse> {
  const { data } = await apiClient.get('/ianaregistrars', { params });
  return data;
}

/**
 * Get IANA Registrar by GurID
 * GET /ianaregistrars/:gurID
 */
export async function getIANARegistrarByGurID(gurID: number): Promise<IANARegistrar> {
  const { data } = await apiClient.get(`/ianaregistrars/${gurID}`);
  return data;
}

/**
 * Count IANA Registrars
 * GET /ianaregistrars/count
 */
export async function getIANARegistrarCount(): Promise<IANARegistrarCountResponse> {
  const { data } = await apiClient.get('/ianaregistrars/count');
  return data;
}

/**
 * Refresh the directory of IANA registrars from IANA's registry now.
 * POST /reference/refresh/iana-registrars (needs registry:policy:admin)
 *
 * The directory is a reference source: the answer says whether IANA's list
 * had changed, and a list much shorter than the stored one is refused with
 * 409 unless force is set. It changes no registrar on the platform.
 */
export async function syncIANARegistrars(force: boolean = false): Promise<ReferenceSourceRefresh> {
  return referenceApi.refreshSource('iana-registrars', force);
}

// =============================================================================
// System Registrar API Functions
// =============================================================================

/**
 * List System Registrars
 * GET /registrars
 */
export async function getRegistrars(
  params?: RegistrarListParams
): Promise<RegistrarListResponse> {
  const { data } = await apiClient.get('/registrars', { params });
  return data;
}

/**
 * Get System Registrar by ClID
 * GET /registrars/:clid
 */
export async function getRegistrarByClID(clid: string): Promise<Registrar> {
  const { data } = await apiClient.get(`/registrars/${encodeURIComponent(clid)}`);
  return data;
}

/**
 * Get System Registrar by GurID
 * GET /registrars/gurid/:gurid
 */
export async function getRegistrarByGurID(gurid: number): Promise<Registrar> {
  const { data } = await apiClient.get(`/registrars/gurid/${gurid}`);
  return data;
}

/**
 * Count System Registrars
 * GET /registrars/count
 */
export async function getRegistrarCount(): Promise<RegistrarCountResponse> {
  const { data } = await apiClient.get('/registrars/count');
  return data;
}

/**
 * Create System Registrar
 * POST /registrars
 */
export async function createRegistrar(registrar: Partial<Registrar>): Promise<Registrar> {
  const { data } = await apiClient.post('/registrars', registrar);
  return data;
}

/**
 * Update System Registrar
 * PUT /registrars/:clid
 */
export async function updateRegistrar(
  clid: string,
  registrar: Partial<Registrar>
): Promise<Registrar> {
  // Ensure ClID in body matches the path parameter for backends that require it
  const incoming = (registrar as any) || {};
  const body = { ...incoming, ClID: clid };
  const { data } = await apiClient.put(`/registrars/${encodeURIComponent(clid)}`, body);
  return data;
}

/**
 * Update System Registrar Status
 * PUT /registrars/:clid/status/:status
 */
export async function updateRegistrarStatus(
  clid: string,
  status: string
): Promise<Registrar> {
  const { data } = await apiClient.put(`/registrars/${encodeURIComponent(clid)}/status/${encodeURIComponent(status)}`);
  return data;
}

/**
 * Set a registrar's connection state
 * PUT /registrars/:clid/connection/:connection (needs epp:credentials:admin)
 */
export async function setRegistrarConnection(
  clid: string,
  connection: RegistrarConnection
): Promise<Registrar> {
  const { data } = await apiClient.put(
    `/registrars/${encodeURIComponent(clid)}/connection/${encodeURIComponent(connection)}`
  );
  return data;
}

/**
 * Provision a registrar from the directory of IANA registrars. Idempotent:
 * a registrar that already has the IANA ID is returned untouched.
 * POST /registrars/provision
 */
export async function provisionRegistrar(req: ProvisionRegistrarRequest): Promise<ProvisionedRegistrar> {
  const { data, status } = await apiClient.post('/registrars/provision', req);
  return { registrar: data, created: status === 201 };
}

/**
 * Delete System Registrar
 * DELETE /registrars/:clid
 */
export async function deleteRegistrar(clid: string): Promise<void> {
  await apiClient.delete(`/registrars/${encodeURIComponent(clid)}`);
}

/**
 * Bulk Create System Registrars
 * POST /registrars/bulk
 */
export async function bulkCreateRegistrars(
  registrars: Partial<Registrar>[]
): Promise<Registrar[]> {
  const { data } = await apiClient.post('/registrars/bulk', registrars);
  return data;
}

// =============================================================================
// Termination cases (ADR 0028, decision 8)
// =============================================================================

/**
 * List the termination cases, newest first. Open cases only unless all is set.
 * GET /registrar-termination-cases
 */
export async function getTerminationCases(all = false): Promise<RegistrarTerminationCase[]> {
  const { data } = await apiClient.get('/registrar-termination-cases', all ? { params: { all: 'true' } } : undefined);
  return data ?? [];
}

/**
 * Record where a terminated registrar's gTLD domains are to land. It moves no
 * domain. Recording it again replaces the earlier destination.
 * PUT /registrar-termination-cases/:id/destination (needs registry:platform:admin)
 */
export async function setTerminationDestination(
  caseID: number,
  req: SetTerminationDestinationRequest
): Promise<RegistrarTerminationCase> {
  const { data } = await apiClient.put(`/registrar-termination-cases/${caseID}/destination`, req);
  return data;
}
