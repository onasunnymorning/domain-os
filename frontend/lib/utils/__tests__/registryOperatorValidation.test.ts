import { describe, expect, it } from 'vitest';
import { validateOperatorEmail, validateOperatorName, validateRyId } from '../registryOperatorValidation';

describe('validateOperatorName', () => {
  it('wants at least three characters', () => {
    expect(validateOperatorName(' AB ')).toBe('Name must be at least 3 characters');
    expect(validateOperatorName('Acme')).toBeNull();
  });
});

describe('validateRyId', () => {
  it('accepts 3 to 16 printable ASCII characters', () => {
    expect(validateRyId('ACME-REG')).toBeNull();
    expect(validateRyId('AB')).toBe('RyID must be at least 3 characters');
    expect(validateRyId('A'.repeat(17))).toBe('RyID must not exceed 16 characters');
    expect(validateRyId('ACMÉ')).toBe('RyID must contain only ASCII characters');
  });

  it('refuses surrounding whitespace instead of trimming it away', () => {
    expect(validateRyId(' ACME')).toBe('RyID cannot start or end with whitespace');
  });
});

describe('validateOperatorEmail', () => {
  it('wants something shaped like an address', () => {
    expect(validateOperatorEmail('')).toBe('Email is required');
    expect(validateOperatorEmail('ops@acme')).toBe('Invalid email address');
    expect(validateOperatorEmail('ops@acme.example')).toBeNull();
  });
});
