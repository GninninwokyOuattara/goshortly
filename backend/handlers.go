package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
)

// Server heartbeat

func IsServerReady() http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			defer r.Body.Close()
			w.WriteHeader(http.StatusOK)
		},
	)
}

// Structs

type ShortenPayload struct {
	LongUrl    string `json:"long_url"`
	Alias      string `json:"alias,omitempty"`
	Expiration string `json:"expiration"`
	UserId     string `json:"user_id"`
}

type ValidRequest struct {
	LongUrl    string
	Alias      string
	Expiration pgtype.Timestamptz
	UserId     string
}

// Functions for handling errors and sending response.

func sendResponse(w http.ResponseWriter, body any, status int, logger *log.Logger) {
	logger.Print("Sending response : ", body)
	w.WriteHeader(status)
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		logger.Printf("Error while encoding response : %v", err)
	}
}

func sendServiceError(w http.ResponseWriter, status int, error any, logger *log.Logger) {
	logger.Print("Sending error : ", error)
	w.WriteHeader(status)
	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(map[string]any{"error": error}); err != nil {
		logger.Printf("Error while encoding response : %v", err)
	}
}

func handleServiceError(w http.ResponseWriter, err error, logger *log.Logger) {

	var gsError *GsError
	if errors.As(err, &gsError) {
		logger.Printf("ServiceError :: %v", err)
		switch gsError.Type {
		case ErrInvalidInput, ErrFieldRequired, ErrMalformedJSON:
			sendServiceError(w, http.StatusBadRequest, gsError.Message, logger)
		case ErrConflict, ErrAlreadyExists, ErrNotFound:
			sendServiceError(w, http.StatusConflict, gsError.Message, logger)
		case ErrTokenNotFound, ErrUnauthorized:
			sendServiceError(w, http.StatusUnauthorized, gsError.Message, logger)
		case ErrShortUrlNotFound:
			sendServiceError(w, http.StatusNotFound, gsError.Message, logger)
		default:
			sendServiceError(w, http.StatusInternalServerError, "Internal Server Error", logger)
		}
		return
	}
	logger.Printf("ServiceError (not gsError) : %v", err)
	sendServiceError(w, http.StatusInternalServerError, "Internal Server Error", logger)

}

// Handlers

func CreateUser(logger *log.Logger, gs GoshortlyService) http.Handler {

	type UserCreationRequest struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	type UserCreationResponse struct {
		Id string `json:"user_id"`
	}

	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			var request UserCreationRequest

			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				sendServiceError(w, http.StatusBadRequest, "Malformed Json", logger)
				return
			}

			id, err := gs.store.CreateUser(r.Context(), request.Username, request.Password)
			if err != nil {
				handleServiceError(w, err, logger)
				return
			}
			sendResponse(w, UserCreationResponse{Id: id}, http.StatusOK, logger)
		},
	)
}

func Login(logger *log.Logger, gs GoshortlyService) http.Handler {

	type LoginRequest struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	type LoginResponse struct {
		Token string `json:"token"`
	}

	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			var request LoginRequest

			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				sendServiceError(w, http.StatusBadRequest, "Malformed Json", logger)
				return
			}

			generatedToken, err := gs.Login(r.Context(), request.Username, request.Password)
			if err != nil {
				handleServiceError(w, err, logger)
				return
			}

			sendResponse(w, LoginResponse{Token: generatedToken}, http.StatusOK, logger)
		},
	)
}

func ShortenUrl(logger *log.Logger, gs GoshortlyService) http.Handler {

	type ShortenRequest struct {
		LongUrl    string `json:"long_url"`
		Alias      string `json:"alias,omitempty"`
		Expiration string `json:"expiration"`
	}

	type ShortenResponse struct {
		ShortUrl  string `json:"short_url"`
		ExpiresAt string `json:"expires_at"`
	}

	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			userId := r.Context().Value("userId")
			var shortenRequest ShortenRequest

			if err := json.NewDecoder(r.Body).Decode(&shortenRequest); err != nil {
				sendServiceError(w, http.StatusBadRequest, "Malformed Json", logger)
				return
			}

			request := ShortenPayload{
				LongUrl:    shortenRequest.LongUrl,
				Alias:      shortenRequest.Alias,
				Expiration: shortenRequest.Expiration,
				UserId:     userId.(string),
			}

			shortUrl, err := gs.Shorten(r.Context(), request, logger)
			if err != nil {
				handleServiceError(w, err, logger)
				return
			}
			sendResponse(w, ShortenResponse{ShortUrl: shortUrl, ExpiresAt: request.Expiration}, http.StatusOK, logger)
		},
	)
}

func RedirectionHandler(logger *log.Logger, gs GoshortlyService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		shortUrl := r.PathValue("shortUrl")
		uuid, longUrl, err := gs.GetLongUrlAndUuid(r.Context(), shortUrl, logger)
		if err != nil {
			handleServiceError(w, err, logger)
			return
		}
		gs.Redirect(w, r, uuid, longUrl)
	})
}

func UserShortenedUrls(logger *log.Logger, gs GoshortlyService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var userId string = r.Context().Value("userId").(string)

		params := r.URL.Query()
		cursor := params.Get("cursor")
		pageSize := params.Get("pageSize")

		value, err := gs.GetUserShortenedUrlList(r.Context(), userId, cursor, pageSize)
		if err != nil {
			handleServiceError(w, err, logger)
			return
		}
		sendResponse(w, value, http.StatusOK, logger)
	})
}
