package main

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Bootstrap struct {
	cache  *redis.Client
	store  *pgxpool.Pool
	logger *log.Logger
}

func NewBootstraper(cache *redis.Client, store *pgxpool.Pool, logger *log.Logger) *Bootstrap {
	return &Bootstrap{
		cache:  cache,
		store:  store,
		logger: logger,
	}
}

func (b *Bootstrap) createStoreSchema(ctx context.Context) {
	const script = `
	BEGIN;

	-- Enable UUID extension
	CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

	-- Users Table
	CREATE TABLE IF NOT EXISTS users (
	    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	    username VARCHAR(100) NOT NULL,
	    password VARCHAR(100) NOT NULL,
	    created_at TIMESTAMPTZ DEFAULT NOW()
	);

	-- URL Mappings Table
	CREATE TABLE IF NOT EXISTS url_mappings (
	    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	    user_id UUID REFERENCES users(id) ON DELETE CASCADE NOT NULL,
	    short_url VARCHAR(20) NOT NULL UNIQUE,
	    long_url TEXT NOT NULL,
	    alias VARCHAR(50) UNIQUE,
	    expiration TIMESTAMPTZ,
	    created_at TIMESTAMPTZ DEFAULT NOW()
	);

	-- Click Tracking Table
	CREATE TABLE IF NOT EXISTS url_clicks (
	    time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    url_id UUID NOT NULL REFERENCES url_mappings(id) ON DELETE CASCADE,
	    ip_address INET,
	    referrer TEXT,
	    user_agent TEXT
	);

	-- Create hypertable for url_clicks
	DO $$
		BEGIN
		    IF NOT EXISTS (
		        SELECT 1
		        FROM _timescaledb_catalog.hypertable
		        WHERE table_name = 'url_clicks'
		    ) THEN
		        PERFORM create_hypertable('url_clicks', 'time');
		    END IF;
	END $$;

	-- Indexes
	CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);
	CREATE INDEX IF NOT EXISTS idx_url_mapping_short_url ON url_mappings(short_url);
	CREATE INDEX IF NOT EXISTS idx_url_mapping_alias ON url_mappings(alias);
	CREATE INDEX IF NOT EXISTS idx_composite_url_time_uuid ON url_mappings(created_at DESC, id DESC);

	COMMIT;
	`

	_, err := b.store.Exec(ctx, script)
	if err != nil {
		b.logger.Fatalf("Fail to create store schema : %v", err)
	}
}

func (b *Bootstrap) createMaterializedViews(ctx context.Context) {
	script := `
	CREATE MATERIALIZED VIEW IF NOT EXISTS url_click_counts
	WITH (timescaledb.continuous = true) AS
	SELECT
	    time_bucket('1 day', time) AS bucket,
	    url_id,
	    COUNT(*) AS total_clicks
	FROM url_clicks
	GROUP BY bucket, url_id;
	`
	_, err := b.store.Exec(ctx, script)
	if err != nil {
		b.logger.Fatalf("Fail to create store materialized views : %v", err)
	}
}

func (b *Bootstrap) configureCache(ctx context.Context) {
	if err := b.cache.Ping(ctx).Err(); err != nil {
		b.logger.Fatalf("Fail to ping cache : %v", err)
	}

	if err := b.cache.ConfigSet(ctx, "maxmemory-policy", "volatile-lfu").Err(); err != nil {
		b.logger.Fatalf("Fail to configure cache : %v", err)
	}
}

func (b *Bootstrap) Init(ctx context.Context) {
	b.logger.Print("Configuring cache...")
	b.configureCache(ctx)
	b.logger.Print("Configuring store...")
	b.createStoreSchema(ctx)
	b.createMaterializedViews(ctx)
}
