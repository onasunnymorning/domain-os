/**
 * What a registry operator's fields must satisfy before the API is asked,
 * shared by every form that creates one. The server validates further; these
 * catch what can be told from the text alone. Each returns the message to
 * show, or null when the value is acceptable.
 */

export function validateOperatorName(name: string): string | null {
  const trimmed = name.trim();
  if (trimmed.length < 3) return 'Name must be at least 3 characters';
  return null;
}

/** EPP clIDType: 3–16 printable ASCII characters, no surrounding whitespace. */
export function validateRyId(ryid: string): string | null {
  const trimmed = ryid.trim();
  if (trimmed.length < 3) return 'RyID must be at least 3 characters';
  if (trimmed.length > 16) return 'RyID must not exceed 16 characters';
  if (!/^[\x20-\x7E]+$/.test(trimmed)) return 'RyID must contain only ASCII characters';
  if (trimmed !== ryid) return 'RyID cannot start or end with whitespace';
  return null;
}

export function validateOperatorEmail(email: string): string | null {
  const trimmed = email.trim();
  if (!trimmed) return 'Email is required';
  // Simple email regex — server validates further
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(trimmed)) return 'Invalid email address';
  return null;
}
