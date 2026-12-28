import { apiClient } from './client';
import type {
  ContactCountResponse,
  ContactDetail,
  ContactListParams,
  ContactListResponse,
  ContactUsage,
} from '@/lib/types/contact';

export async function getContacts(params?: ContactListParams): Promise<ContactListResponse> {
  const { data } = await apiClient.get('/contacts', { params });
  return data;
}

export async function getContactCount(params?: ContactListParams): Promise<ContactCountResponse> {
  const { data } = await apiClient.get('/contacts/count', { params });
  return data;
}

export async function getContact(id: string): Promise<ContactDetail> {
  const { data } = await apiClient.get(`/contacts/${encodeURIComponent(id)}`);
  return data;
}

export async function getContactUsage(id: string): Promise<ContactUsage> {
  const { data } = await apiClient.get(`/contacts/${encodeURIComponent(id)}/usage`);
  return data;
}
