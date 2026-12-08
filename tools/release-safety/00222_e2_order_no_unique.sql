-- +goose Up
ALTER TABLE late_payment_cases ADD CONSTRAINT e2_order_no_key UNIQUE (order_no);
-- +goose Down
ALTER TABLE late_payment_cases DROP CONSTRAINT e2_order_no_key;
