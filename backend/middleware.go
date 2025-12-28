package main

import (
	"context"
	"log"
	"net/http"
	"strings"
)

func AuthRequired(logger *log.Logger, gs *GoshortlyService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authorization := r.Header.Get("Authorization")
			token := strings.TrimPrefix(authorization, "Bearer ")
			userId, err := gs.cache.GetUserIdByToken(r.Context(), token)
			if err != nil {
				handleServiceError(w, err, logger)
				return
			}
			passedCtx := context.WithValue(r.Context(), "userId", userId)
			next.ServeHTTP(w, r.WithContext(passedCtx))
		})
	}
}
