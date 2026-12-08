import { describe, expect, it } from 'vitest';
import { formatRelativeTime, formatRupiah } from './format';
import { validateOrderInput, validatePositiveInt, validateProductInput } from './validation';

describe('formatRupiah', () => {
  it('formats zero and positive integers with IDR prefix and dot separators', () => {
    expect(formatRupiah(0)).toBe('Rp 0');
    expect(formatRupiah(450000)).toBe('Rp 450.000');
    expect(formatRupiah(1750000)).toBe('Rp 1.750.000');
  });
});

describe('formatRelativeTime', () => {
  const now = new Date('2026-12-08T12:00:00Z');

  it('returns Never for null or invalid dates', () => {
    expect(formatRelativeTime(null, now)).toBe('Never');
    expect(formatRelativeTime('not-a-date', now)).toBe('Never');
  });

  it('formats seconds, minutes, hours, and days ago', () => {
    expect(formatRelativeTime('2026-12-08T11:59:30Z', now)).toBe('just now');
    expect(formatRelativeTime('2026-12-08T11:45:00Z', now)).toBe('15m ago');
    expect(formatRelativeTime('2026-12-08T10:00:00Z', now)).toBe('2h ago');
    expect(formatRelativeTime('2026-12-05T12:00:00Z', now)).toBe('3d ago');
  });
});

describe('validatePositiveInt', () => {
  it('rejects zero, negatives, and decimals', () => {
    expect(validatePositiveInt(0)).not.toBeNull();
    expect(validatePositiveInt(-3)).not.toBeNull();
    expect(validatePositiveInt(1.5)).not.toBeNull();
  });

  it('accepts positive whole integers', () => {
    expect(validatePositiveInt(1)).toBeNull();
    expect(validatePositiveInt(25)).toBeNull();
  });
});

describe('validateProductInput', () => {
  it('rejects missing sku, missing name, or negative price', () => {
    expect(validateProductInput({ sku: '', name: 'Item', price: 1000 })).not.toBeNull();
    expect(validateProductInput({ sku: 'SKU-1', name: '  ', price: 1000 })).not.toBeNull();
    expect(validateProductInput({ sku: 'SKU-1', name: 'Item', price: -1 })).not.toBeNull();
  });

  it('accepts valid product input', () => {
    expect(validateProductInput({ sku: 'SKU-1', name: 'Item', price: 0 })).toBeNull();
  });
});

describe('validateOrderInput', () => {
  it('rejects empty customer, empty items, duplicate SKUs, and invalid qty', () => {
    expect(validateOrderInput('', [{ sku: 'SKU-001', qty: 1 }])).not.toBeNull();
    expect(validateOrderInput('Budi', [])).not.toBeNull();
    expect(
      validateOrderInput('Budi', [
        { sku: 'SKU-001', qty: 1 },
        { sku: 'SKU-001', qty: 2 },
      ]),
    ).toContain('Duplicate SKU');
    expect(validateOrderInput('Budi', [{ sku: 'SKU-001', qty: 0 }])).not.toBeNull();
  });

  it('accepts valid multi-item order input', () => {
    expect(
      validateOrderInput('Toko Maju', [
        { sku: 'SKU-001', qty: 2 },
        { sku: 'SKU-002', qty: 1 },
      ]),
    ).toBeNull();
  });
});
