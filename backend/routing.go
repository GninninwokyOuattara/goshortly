package main

import (
	"log"
	"net/http"
)

func AddRoutes(
	mux *http.ServeMux,
	logger *log.Logger,
	gs GoshortlyService,
) {

	authRequiredMiddleware := AuthRequired(logger, &gs)

	mux.Handle("/api/v1/health", IsServerReady())

	mux.Handle("GET /{shortUrl}", RedirectionHandler(logger, gs))
	mux.Handle("POST /api/v1/login", Login(logger, gs))
	mux.Handle("POST /api/v1/urls", authRequiredMiddleware(ShortenUrl(logger, gs)))
	mux.Handle("GET /api/v1/urls", authRequiredMiddleware(UserShortenedUrls(logger, gs)))
	// mux.Handle("GET /api/v1/urls/count", authRequiredMiddleware(UserShortenedUrls(logger, gs))) | TODO
	mux.Handle("POST /api/v1/users", CreateUser(logger, gs))

}
