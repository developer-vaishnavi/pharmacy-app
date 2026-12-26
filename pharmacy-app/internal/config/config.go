// Package config reads settings from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Addr, BaseDomain     string
	AppDSN, PublicDSN    string
	RequireAdminApproval bool
	ShowQuantities       bool
}

func Load() (Config, error) {
	c := Config{
		Addr:       get("ADDR", ":8080"),
		BaseDomain: get("BASE_DOMAIN", "localhost"),
		AppDSN:     os.Getenv("APP_DSN"),
		PublicDSN:  os.Getenv("PUBLIC_DSN"),
	}
	if c.AppDSN == "" || c.PublicDSN == "" {
		return c, fmt.Errorf("APP_DSN and PUBLIC_DSN are required")
	}
	var err error
	if c.RequireAdminApproval, err = strconv.ParseBool(get("REQUIRE_ADMIN_APPROVAL", "true")); err != nil {
		return c, fmt.Errorf("REQUIRE_ADMIN_APPROVAL: %w", err)
	}
	if c.ShowQuantities, err = strconv.ParseBool(get("SHOW_QUANTITIES", "false")); err != nil {
		return c, fmt.Errorf("SHOW_QUANTITIES: %w", err)
	}
	return c, nil
}

func get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
