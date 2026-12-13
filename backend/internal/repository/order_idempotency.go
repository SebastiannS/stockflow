package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"stockflow-backend/internal/model"
)

// ClaimOrderKey reserves a key inside the same transaction as the order.
func (t *OrderTransaction) ClaimOrderKey(ctx context.Context, key, fingerprint string) (bool, error) {
	tag, err := t.tx.Exec(ctx, `
		INSERT INTO order_idempotency (idempotency_key, request_hash)
		VALUES ($1, $2)
		ON CONFLICT (idempotency_key) DO NOTHING
	`, key, fingerprint)
	if err != nil {
		return false, fmt.Errorf("claim order idempotency key: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (t *OrderTransaction) ReadOrderResult(ctx context.Context, key string) (string, model.SalesOrder, error) {
	var fingerprint string
	var response []byte
	err := t.tx.QueryRow(ctx, `
		SELECT request_hash, order_response
		FROM order_idempotency
		WHERE idempotency_key = $1
	`, key).Scan(&fingerprint, &response)
	if err != nil {
		return "", model.SalesOrder{}, fmt.Errorf("load saved order response: %w", err)
	}
	var order model.SalesOrder
	if err := json.Unmarshal(response, &order); err != nil {
		return "", model.SalesOrder{}, fmt.Errorf("decode saved order response: %w", err)
	}
	return fingerprint, order, nil
}

func (t *OrderTransaction) SaveOrderResult(ctx context.Context, key string, order model.SalesOrder) error {
	response, err := json.Marshal(order)
	if err != nil {
		return fmt.Errorf("encode order response: %w", err)
	}
	tag, err := t.tx.Exec(ctx, `
		UPDATE order_idempotency
		SET order_response = $2::jsonb
		WHERE idempotency_key = $1
	`, key, string(response))
	if err != nil {
		return fmt.Errorf("save order response: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("save order response: reserved key missing")
	}
	return nil
}
