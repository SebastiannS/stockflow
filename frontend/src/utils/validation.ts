import type { OrderItemInput } from '../types/api';

export function validatePositiveInt(value: number): string | null {
  if (!Number.isInteger(value) || value <= 0) {
    return 'Quantity must be a whole number greater than 0.';
  }
  return null;
}

export function validateProductInput(input: {
  sku: string;
  name: string;
  price: number;
}): string | null {
  if (!input.sku.trim()) {
    return 'SKU is required.';
  }
  if (!input.name.trim()) {
    return 'Product name is required.';
  }
  if (!Number.isInteger(input.price) || input.price < 0) {
    return 'Price must be a whole number >= 0.';
  }
  return null;
}

export function validateOrderInput(customer: string, items: OrderItemInput[]): string | null {
  if (!customer.trim()) {
    return 'Customer name is required.';
  }
  if (items.length === 0) {
    return 'Add at least one item to the order.';
  }

  const seen = new Set<string>();
  for (const item of items) {
    const sku = item.sku.trim();
    if (!sku) {
      return 'Every item must have a SKU selected.';
    }
    if (seen.has(sku)) {
      return `Duplicate SKU in order: ${sku}`;
    }
    seen.add(sku);

    const qtyErr = validatePositiveInt(item.qty);
    if (qtyErr) {
      return `${sku}: ${qtyErr}`;
    }
  }

  return null;
}
