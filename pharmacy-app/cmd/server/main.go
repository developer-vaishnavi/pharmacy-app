package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"pharmacy-app/internal/auth"
	"pharmacy-app/internal/config"
	"pharmacy-app/internal/db"
	"pharmacy-app/internal/licence"
	"pharmacy-app/internal/pharmacist"
	"pharmacy-app/internal/price"
	"pharmacy-app/internal/stock"
	"pharmacy-app/internal/web"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	app, err := db.Open(ctx, cfg.AppDSN)
	if err != nil {
		log.Fatalf("app database: %v", err)
	}
	public, err := db.Open(ctx, cfg.PublicDSN)
	if err != nil {
		log.Fatalf("public database: %v", err)
	}

	s := &web.Server{BaseDomain: cfg.BaseDomain, App: app, Public: public,
		StaticDir: "/web",
		Price:     &price.Handler{DB: app},
		Licence:   &licence.Handler{DB: app}, PhotoDir: "/data/photos", ShowQuantities: cfg.ShowQuantities,
		Pharmacist: &pharmacist.Handler{DB: app, Dir: "/data/photos"},
		Stock:      &stock.Handler{DB: app, ShowQuantities: cfg.ShowQuantities},
		Auth: &auth.Handler{DB: app, LogOTP: os.Getenv("DEV_LOG_OTP") == "true",
			SecureCookie: os.Getenv("SECURE_COOKIE") != "false"}}
	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      s.Handler(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  time.Minute,
	}
	log.Printf("listening on %s", cfg.Addr)
	log.Fatal(srv.ListenAndServe())
}
