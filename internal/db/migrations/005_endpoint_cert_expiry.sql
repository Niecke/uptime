-- +goose Up
ALTER TABLE endpoints ADD COLUMN cert_expires_at DATETIME;

-- +goose Down
ALTER TABLE endpoints DROP COLUMN cert_expires_at;
