// Package devconfig restricts the development account service to local use.
package devconfig

import (
	"fmt"
	"net/url"
	"os"
)

func DatabaseURL() (string, error) {
	if environment := os.Getenv("APP_ENV"); environment != "" && environment != "development" && environment != "test" {
		return "", fmt.Errorf("the local account service only supports development/test; use the planned identity provider for production")
	}
	password := os.Getenv("POSTGRES_PASSWORD")
	if password == "" {
		return "", fmt.Errorf("POSTGRES_PASSWORD is missing; load the root .env.local")
	}
	dsn := &url.URL{Scheme: "postgres", User: url.UserPassword("yingxiang", password), Host: "127.0.0.1:15432", Path: "/yingxiang", RawQuery: "sslmode=disable"}
	return dsn.String(), nil
}
