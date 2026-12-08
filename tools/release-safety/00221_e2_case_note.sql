-- +goose Up
ALTER TABLE late_payment_cases ADD COLUMN e2_note text;
-- +goose Down
ALTER TABLE late_payment_cases DROP COLUMN e2_note;
