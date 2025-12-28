package main

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Claim struct {
	userId string
	jwt.RegisteredClaims
}

var SignedTokenKey = []byte("SuperDuperBigBadSignatorTokenator2000ChuckNorris")

func keyFunc(token *jwt.Token) (any, error) {
	return SignedTokenKey, nil
}

func GenerateUserToken(userId string) (string, time.Time, error) {
	tokenExp := time.Now().Add(24 * time.Hour)
	claims := Claim{
		userId,
		jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(tokenExp),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(SignedTokenKey)
	if err != nil {
		return "", time.Time{}, &GsError{ErrInternal, fmt.Sprintf("Failure to generate token for id %s", userId), err}
	}
	return tokenString, tokenExp, nil
}

func ParseUserToken(tokenString string) (string, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claim{}, keyFunc)
	if err != nil {
		return "", &GsError{ErrInternal, fmt.Sprintf("Failure to parse token %s", tokenString), err}
	}
	claims, ok := token.Claims.(*Claim)
	if !ok {
		return "", &GsError{ErrInternal, fmt.Sprintf("Failure to retrieve  claims from token %s", tokenString), nil}
	}
	return claims.userId, nil
}
