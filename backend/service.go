package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type User struct {
	Id       string
	Username string
	Password string
}

type Storer interface {
	GetLongUrlAndUuid(ctx context.Context, shortUrl string) (string, string, error)
	InsertShortenedUrl(ctx context.Context, r ValidRequest, shortUrl string) (string, error)
	CreateUser(ctx context.Context, username, password string) (string, error)
	GetUserByUsername(ctx context.Context, username string) (User, error)
	GetUserUrlsById(ctx context.Context, userId string, timestamp pgtype.Timestamptz, uuid string, pageSize string) ([]UrlData, error)
}

type Cacher interface {
	GetLongUrlUsingShortUrl(ctx context.Context, shortUrl string) (string, string, error)
	InsertUrlMapping(ctx context.Context, uuid string, longUrl string, shortUrl string) error
	GetAndIncrementGlobalCounter(ctx context.Context) (uint64, error)
	SetUserIdByToken(ctx context.Context, token string, userId string) error
	GetUserIdByToken(ctx context.Context, token string) (string, error)
}

type Broker interface {
	Push(ctx context.Context, topic string, data any) error
}

type ClickData struct {
	Ip        string
	Referer   string
	UserAgent string
	UrlId     string
}

type GoshortlyService struct {
	Broker                Broker
	cache                 Cacher
	Logger                *log.Logger
	store                 Storer
	clicksProcessingQueue chan ClickData
}

func NewGoshortlyService(broker Broker, cache Cacher, store Storer, logger *log.Logger) GoshortlyService {
	gs := GoshortlyService{
		Broker:                broker,
		cache:                 cache,
		Logger:                logger,
		store:                 store,
		clicksProcessingQueue: make(chan ClickData, 1000),
	}

	for range 5 {
		go gs.startClicksWorker()
	}

	return gs
}

func (gs *GoshortlyService) startClicksWorker() {

	for data := range gs.clicksProcessingQueue {
		valuesMap := map[string]string{
			"url_id":     data.UrlId,
			"ip_address": data.Ip,
			"referer":    data.Referer,
			"user_agent": data.UserAgent,
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		err := gs.Broker.Push(ctx, "goshortly:visits", valuesMap)
		if err != nil {
			gs.Logger.Print(err.Error())
		}
	}
}

func (gs *GoshortlyService) GenerateBase62ShortUrl(counter uint64) string {
	var i big.Int
	i.SetUint64(counter)
	return i.Text(62)
}

func (gs *GoshortlyService) Shorten(ctx context.Context, request ShortenPayload, logger *log.Logger) (string, error) {

	if err := IsShortenRequestPayloadValid(&request); err != nil {
		return "", err
	}
	parsedExpiration, err := ParseExpiration(request.Expiration)
	if err != nil {
		return "", err
	}
	validRequest := ValidRequest{LongUrl: request.LongUrl, Alias: request.Alias, Expiration: parsedExpiration, UserId: request.UserId}

	var shortUrl string
	if validRequest.Alias != "" {
		shortUrl = validRequest.Alias
	} else {
		currentCount, err := gs.cache.GetAndIncrementGlobalCounter(ctx)
		if err != nil {
			return "", err
		}
		shortUrl = gs.GenerateBase62ShortUrl(currentCount)
	}
	_, err = gs.store.InsertShortenedUrl(ctx, validRequest, shortUrl)
	if err != nil {
		return "", err
	}
	return shortUrl, nil
}

func (gs *GoshortlyService) GetLongUrlAndUuid(ctx context.Context, shortUrl string, logger *log.Logger) (string, string, error) {
	uuid, longUrl, err := gs.cache.GetLongUrlUsingShortUrl(ctx, shortUrl)
	if err == nil {
		return uuid, longUrl, nil
	}
	uuid, longUrl, err = gs.store.GetLongUrlAndUuid(ctx, shortUrl)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", &GsError{ErrShortUrlNotFound, "Url not found", fmt.Errorf("url was not found in postgres: %w", err)}
	}
	if err != nil {
		return "", "", &GsError{ErrInternal, "Failure to get long url from database", fmt.Errorf("error getting long url: %w", err)}
	}

	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = gs.cache.InsertUrlMapping(bgCtx, uuid, longUrl, shortUrl)
	}()
	return uuid, longUrl, nil

}

func (gs *GoshortlyService) Login(ctx context.Context, username string, password string) (string, error) {
	user, err := gs.store.GetUserByUsername(ctx, username)
	if err != nil {
		return "", err
	}

	if err := CompareHashAndPassword(user.Password, password); err != nil {
		return "", err
	}

	generatedToken, _, err := GenerateUserToken(user.Id)
	if err != nil {
		return "", err
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = gs.cache.SetUserIdByToken(ctx, generatedToken, user.Id)
	}()

	return generatedToken, nil

}

func (gs *GoshortlyService) Redirect(w http.ResponseWriter, r *http.Request, url_id string, longUrl string) {
	http.Redirect(w, r, longUrl, http.StatusFound)

	ipAddress := r.Header.Get("X-Forwarded-For")
	if ipAddress == "" {
		ipAddress = r.Header.Get("X-Real-IP")
	}
	if ipAddress == "" {
		ipAddress = r.RemoteAddr
	}
	ipAddress = GetCleanIP(ipAddress)

	referer := r.Header.Get("Referer")
	userAgent := r.Header.Get("User-Agent")

	clickData := ClickData{
		Ip:        ipAddress,
		Referer:   referer,
		UserAgent: userAgent,
		UrlId:     url_id,
	}
	select {
	case gs.clicksProcessingQueue <- clickData:
	default:
		gs.Logger.Print("Click queue full, dropping log for " + url_id)
	}
}

type UserShortenedUrlsResponse struct {
	NextCursor string    `json:"next_cursor"`
	Data       []UrlData `json:"data"`
}

func (gs *GoshortlyService) GetUserShortenedUrlList(ctx context.Context, userId string, cursor string, pageSize string) (UserShortenedUrlsResponse, error) {
	intPageSize, err := strconv.Atoi(pageSize)
	if err != nil {
		return UserShortenedUrlsResponse{}, &GsError{
			Type:     ErrInvalidInput,
			Message:  fmt.Sprintf("Invalid page size value : %s. Must be a positive integer.", pageSize),
			Internal: fmt.Errorf("Invalid page size value : %w", err),
		}
	}
	timestamp, uuid, err := ExtractTimestampAndUuidFromCursor(cursor)
	if err != nil {
		return UserShortenedUrlsResponse{}, err
	}
	intPageSize += 1
	value, err := gs.store.GetUserUrlsById(ctx, userId, timestamp, uuid, strconv.Itoa(intPageSize))
	if err != nil {
		return UserShortenedUrlsResponse{}, err
	}

	nextCursor := GetNextCursor(value, intPageSize)
	var finalData []UrlData
	if nextCursor != "" {
		finalData = value[:len(value)-1]
	} else {
		finalData = value
	}

	return UserShortenedUrlsResponse{NextCursor: nextCursor, Data: finalData}, nil

}

func ExtractTimestampAndUuidFromCursor(cursor string) (pgtype.Timestamptz, string, error) {
	var timestamp pgtype.Timestamptz
	var uuid string
	if cursor == "" {
		timestamp = pgtype.Timestamptz{Time: time.Now(), Valid: true}
		uuid = "ffffffff-ffff-ffff-ffff-ffffffffffff"
	} else {
		t, u, err := DecodeTimestampAndUuid(cursor)
		if err != nil {
			return pgtype.Timestamptz{}, "", err
		}
		timestamp = t
		uuid = u
	}
	return timestamp, uuid, nil
}

func GetNextCursor(result []UrlData, pageSize int) string {
	if len(result) < pageSize {
		return ""
	}
	lastValue := result[len(result)-2]
	t := lastValue.Created_at
	u := lastValue.Id
	nextCursor := EncodeTimestampAndUuid(t.Time.Format(time.RFC3339), u)
	return nextCursor
}
