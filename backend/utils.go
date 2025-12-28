package main

import (
	"encoding/base64"
	"fmt"
	"net"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

var (
	reURL        = regexp.MustCompile(`^(?:http(s)?:\/\/)?[\w.-]+(?:\.[\w\.-]+)+[\w\-\._~:/?#[\]@!\$&'\(\)\*\+,;=.]+$`)
	reAlias      = regexp.MustCompile(`^[a-zA-Z0-9_]{1,255}$`)
	reUUID       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	reExpiration = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z)$`)
)

func IsShortenRequestPayloadValid(r *ShortenPayload) error {
	if r.UserId == "" {
		return &GsError{ErrFieldRequired, "user_id required", nil}
	}
	if r.LongUrl == "" {
		return &GsError{ErrFieldRequired, "long_url required", nil}
	}

	if err := ValidateLongUrl(r.LongUrl); err != nil {
		return err
	}
	if r.Alias != "" {
		if err := ValidateUrlAlias(r.Alias); err != nil {
			return err
		}

	}
	if err := ValidateUserId(r.UserId); err != nil {
		return err
	}
	return nil
}

func ValidateUserId(userId string) error {
	if !reUUID.MatchString(userId) {
		return &GsError{ErrInvalidInput, "malformed user id", nil}
	}
	return nil
}

func ValidateLongUrl(url string) error {
	if !reURL.MatchString(url) {
		return &GsError{ErrInvalidInput, "malformed long url", nil}
	}
	return nil

}

func ParseExpiration(expiration string) (pgtype.Timestamptz, error) {
	var exp pgtype.Timestamptz
	if expiration == "" {
		exp = pgtype.Timestamptz{Valid: false}
		return exp, nil
	} else {
		t, err := time.Parse(time.RFC3339, expiration)
		if err != nil {
			return exp, &GsError{ErrInvalidInput, fmt.Sprintf("%s is not a valid expiration date", expiration), err}
		}
		current_time := time.Now()
		if t.Before(current_time) {
			return exp, &GsError{ErrInternal, "expiration time cannot be in the past", nil}
		}
		exp = pgtype.Timestamptz{Time: t, Valid: true}
		return exp, nil
	}
}

func ValidateUrlAlias(alias string) error {
	if !reAlias.MatchString(alias) {
		return &GsError{ErrInvalidInput, fmt.Sprintf("%s is not a valid alias", alias), nil}
	}
	return nil
}

func EncodeTimestampAndUuid(timestamp, uuid string) string {
	data := []byte(timestamp + uuid)
	dst := make([]byte, base64.StdEncoding.EncodedLen(len(data)))
	base64.StdEncoding.Encode(dst, data)
	return string(dst)
}

func DecodeTimestampAndUuid(encoded string) (pgtype.Timestamptz, string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return pgtype.Timestamptz{Valid: false}, "", &GsError{
			Type:     ErrInternal,
			Message:  "Fail to decode timestamp and uuid",
			Internal: fmt.Errorf("Fail to decode timestamp and uuid %w", err),
		}
	}
	length := len(data)
	timestampLength := length - 36
	timestamp := string(data[:timestampLength])
	t, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		return pgtype.Timestamptz{Valid: false}, "", &GsError{ErrInvalidInput, fmt.Sprintf("%s is not a valid date format", timestamp), err}
	}
	uuid := string(data[timestampLength:])
	return pgtype.Timestamptz{Time: t, Valid: true}, uuid, nil
}

func GetCleanIP(address string) string {
	ip, _, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}
	return ip
}
