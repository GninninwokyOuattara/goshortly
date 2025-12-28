package main

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

func HashPassword(pwd string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	if err != nil {
		return "", &GsError{ErrInternal, fmt.Sprintf("Failure to hash password %s", pwd), err}
	}
	return string(bytes), nil
}

func CompareHashAndPassword(hashedPassword, password string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password)); err != nil {
		return &GsError{ErrInternal, fmt.Sprintf("Failure to compare password %s", password), err}
	}
	return nil
}
