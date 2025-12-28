package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	COUNTER_KEY             = "goshortly:global_counter"
	URL_MAPPINGS_KEY        = "goshortly:url_mappings"
	USER_TOKEN_MAPPINGS_KEY = "goshortly:user_token_mappings"
)

func NewRedisClient(ctx context.Context, logger *log.Logger) *redis.Client {
	rdb := redis.NewClient(&redis.Options{
		Addr:         ":6379",
		DialTimeout:  10 * time.Second,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		PoolSize:     10,
		PoolTimeout:  30 * time.Second,
	})

	if err := rdb.Ping(ctx).Err(); err != nil {
		logger.Fatalf("Fail to ping cache : %v", err)
	}
	return rdb
}

type redisCache struct {
	conn *redis.Client
}

func NewRedisStore(r *redis.Client) redisCache {
	return redisCache{conn: r}
}

func (r *redisCache) GetLongUrlUsingShortUrl(ctx context.Context, shortUrl string) (string, string, error) {
	type UrlMapping struct {
		Uuid    string `json:"uuid"`
		LongUrl string `json:"long_url"`
	}
	key := URL_MAPPINGS_KEY + ":" + shortUrl
	val, err := r.conn.JSONGet(ctx, key, "$").Result()
	if err != nil {
		return "", "", &GsError{ErrInternal, "Failed to get url mapping from redis", err}
	}
	var mappings []UrlMapping
	err = json.Unmarshal([]byte(val), &mappings)
	if err != nil {
		return "", "", &GsError{ErrInternal, "Failed to unmarshal url mapping from redis", err}
	}
	if len(mappings) < 1 {
		return "", "", &GsError{ErrInternal, "No value found in redis", err}
	}
	return mappings[0].Uuid, mappings[0].LongUrl, nil
}

func (r *redisCache) InsertUrlMapping(ctx context.Context, uuid string, longUrl string, shortUrl string) error {
	key := URL_MAPPINGS_KEY + ":" + shortUrl
	value := map[string]string{"long_url": longUrl, "uuid": uuid}
	ttl := 30 * time.Minute

	pipe := r.conn.TxPipeline()
	pipe.JSONSet(ctx, key, "$", value)
	pipe.Expire(ctx, key, ttl)
	_, err := pipe.Exec(ctx)

	if err != nil {
		return &GsError{ErrInternal, "Failed to insert url mapping in redis", err}
	}
	return nil
}

func (r *redisCache) GetAndIncrementGlobalCounter(ctx context.Context) (uint64, error) {
	value, err := r.conn.Incr(ctx, COUNTER_KEY).Uint64()
	if err != nil {
		return 0, ErrInternal
	}
	return value, nil
}

func (r *redisCache) SetUserIdByToken(ctx context.Context, token string, userId string) error {
	ttl := 24 * time.Hour
	_, err := r.conn.SetEx(ctx, USER_TOKEN_MAPPINGS_KEY+":"+token, userId, ttl).Result()
	if err != nil {
		return err
	}
	return nil
}

func (r *redisCache) GetUserIdByToken(ctx context.Context, token string) (string, error) {
	userId, err := r.conn.Get(ctx, USER_TOKEN_MAPPINGS_KEY+":"+token).Result()
	if err == redis.Nil {
		return "", &GsError{ErrTokenNotFound, "Unauthorized", fmt.Errorf("provided token not found %w", err)}
	}
	if err != nil {
		return "", err
	}
	return userId, nil
}

type redisBrocker struct {
	conn *redis.Client
}

func NewRedisBroker(r *redis.Client) redisBrocker {
	return redisBrocker{conn: r}
}

func (r *redisBrocker) Push(ctx context.Context, topic string, data any) error {
	args := redis.XAddArgs{
		Stream: topic,
		Values: data,
	}
	if err := r.conn.XAdd(ctx, &args).Err(); err != nil {
		return &GsError{
			Type:     ErrInternal,
			Message:  "Failed to push message to broker",
			Internal: fmt.Errorf("Failed to push message to broker : %w", err),
		}
	}
	return nil
}
