package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const databaseCreationScript = `CREATE DATABASE goshortly`

func NewPostgresConnection(ctx context.Context, logger *log.Logger) *pgxpool.Pool {
	conn, err := pgxpool.New(ctx, "postgres://postgres:postgres@localhost:5455/goshortly")
	if err != nil {
		logger.Fatalf("Fail to connect to postres db : %v", err)
	}
	return conn
}

type pgStore struct {
	conn *pgxpool.Pool
}

func NewPgStore(conn *pgxpool.Pool) pgStore {
	return pgStore{conn: conn}
}

func (pg *pgStore) InsertShortenedUrl(ctx context.Context, r ValidRequest, shortUrl string) (string, error) {
	var id string
	query := `INSERT INTO url_mappings (long_url, alias, expiration, user_id, short_url) VALUES ($1, $2, $3, $4, $5) RETURNING id`
	err := pg.conn.QueryRow(ctx, query, r.LongUrl, pgtype.Text{String: r.Alias, Valid: r.Alias != ""}, r.Expiration, r.UserId, shortUrl).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		switch errors.As(err, &pgErr); pgErr.Code {
		case "23503":
			return "", &GsError{ErrConflict, fmt.Sprintf("user %s not found", r.UserId), pgErr}
		case "23505":
			return "", &GsError{ErrConflict, fmt.Sprintf("alias %s already in use", r.Alias), pgErr}
		}
		return "", &GsError{ErrInternal, "failed to insert url mapping", err}
	}
	return id, nil
}

func (pg *pgStore) GetLongUrlAndUuid(ctx context.Context, shortUrl string) (string, string, error) {

	currentTime := pgtype.Timestamptz{Time: time.Now()}
	query := `select id, long_url from url_mappings um where um.short_url = $1 or um.alias = $1 and um.expiration <= $2`
	var id string
	var longUrl string
	err := pg.conn.QueryRow(ctx, query, shortUrl, currentTime).Scan(&id, &longUrl)
	if err != nil {
		return id, longUrl, err
	}
	return id, longUrl, nil
}

func (pg *pgStore) CreateUser(ctx context.Context, username, password string) (string, error) {
	encryptedPwd, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	query := `INSERT INTO users (username, password) VALUES ($1, $2) RETURNING id`
	var id string
	err = pg.conn.QueryRow(ctx, query, username, encryptedPwd).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, nil
}

func (pg *pgStore) GetUserByUsername(ctx context.Context, username string) (User, error) {
	query := `SELECT id, password FROM users WHERE username = $1`
	var id string
	var pwd string
	err := pg.conn.QueryRow(ctx, query, username).Scan(&id, &pwd)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, &GsError{ErrUnauthorized, "username or password incorrect", err}
	}
	if err != nil {
		return User{}, &GsError{ErrInternal, "Failure to get user from database", err}
	}
	return User{Id: id, Username: username, Password: pwd}, nil
}

type UrlData struct {
	Id         string             `json:"id"`
	LongUrl    string             `json:"long_url"`
	Short_url  string             `json:"short_url"`
	Clicks     int                `json:"clicks"`
	Created_at pgtype.Timestamptz `json:"created_at"`
	Expiration pgtype.Timestamptz `json:"expiration"`
	Active     bool               `json:"active"`
}

func (pg *pgStore) GetUserUrlsById(ctx context.Context, userId string, timestamp pgtype.Timestamptz, uuid string, pageSize string) ([]UrlData, error) {
	query := `
	SELECT COALESCE(json_agg(r), '[]'::json) FROM (
  		SELECT um.id, um.long_url, um.short_url,
        	COALESCE(ucc.total_clicks, 0) AS clicks,
         	um.created_at,
          	um.expiration,
           	(um.expiration IS NULL OR um.expiration > NOW()) AS active
         FROM url_mappings um
         LEFT JOIN url_click_counts ucc ON ucc.url_id = um.id
    WHERE um.user_id = $1
    AND (um.created_at, um.id) < ($2, $3)
    ORDER BY um.created_at DESC, um.id DESC
    LIMIT $4
	) r;`

	var data []byte
	err := pg.conn.QueryRow(ctx, query, userId, timestamp, uuid, pageSize).Scan(&data)
	if err != nil {
		return nil, &GsError{ErrInternal, "Failure to fetch users urls from the database.", err}
	}

	var result []UrlData
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, &GsError{ErrInternal, "Failure to parse database response.", err}
	}

	return result, nil
}
