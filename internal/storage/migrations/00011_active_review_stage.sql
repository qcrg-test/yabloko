-- +goose Up
ALTER TABLE verification_jobs ADD COLUMN active_stage TEXT CHECK (active_stage IN ('L1','L2'));
