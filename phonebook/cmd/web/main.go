package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"phonebook.astu.ru/pkg/models/postgresql"
)

type application struct {
	store        *postgresql.Store
	pages        *template.Template
	sessions     sessionStore
	attempts     loginLimiter
	trustedProxy netip.Addr
	username     string
	password     [32]byte
	secure       bool
}

type credentials struct {
	Login string `json:"login"`
	Pass  string `json:"pass"`
}

func adminConfig() (credentials, error) {
	if pass := os.Getenv("PHONEBOOK_ADMIN_PASSWORD"); pass != "" {
		name := os.Getenv("PHONEBOOK_ADMIN_LOGIN")
		if name == "" {
			name = "admin"
		}
		return credentials{name, pass}, nil
	}
	var c credentials
	data, err := os.ReadFile("admin.json")
	if err != nil {
		return credentials{}, err
	}
	if json.Unmarshal(data, &c) != nil || c.Login == "" || c.Pass == "" {
		return credentials{}, errors.New("invalid admin config")
	}
	return c, nil
}

func dbConfig(dsn string) (*pgxpool.Config, error) {
	if dsn == "" {
		dsn = os.Getenv("PHONEBOOK_DSN")
	}
	if dsn == "" {
		var c struct {
			credentials
			Host     string `json:"host"`
			Port     string `json:"port"`
			Database string `json:"database"`
			SSLMode  string `json:"sslmode"`
		}
		data, err := os.ReadFile("db.json")
		if err != nil || json.Unmarshal(data, &c) != nil || c.Host == "" || c.Login == "" || c.Port == "" {
			return nil, errors.New("Укажите PHONEBOOK_DSN или проверьте db.json")
		}
		if c.Database == "" {
			c.Database = "phonebook"
		}
		u := url.URL{Scheme: "postgres", Host: net.JoinHostPort(c.Host, c.Port), User: url.UserPassword(c.Login, c.Pass), Path: "/" + c.Database}
		if c.SSLMode != "" {
			u.RawQuery = url.Values{"sslmode": {c.SSLMode}}.Encode()
		}
		dsn = u.String()
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("Проверьте параметры подключения к PostgreSQL")
	}
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	}
	// После перезапуска БД отбрасываем устаревшие соединения до выполнения SQL.
	cfg.BeforeAcquire = func(ctx context.Context, conn *pgx.Conn) bool { return conn.Ping(ctx) == nil }
	return cfg, nil
}

func main() {
	addr := flag.String("addr", ":8080", "Сетевой адрес HTTP")
	dsn := flag.String("dsn", "", "Строка подключения к PostgreSQL")
	secure := flag.Bool("secure-cookie", true, "Требовать HTTPS для cookie сессии")
	proxy := flag.String("trusted-proxy", "", "IP прокси, который перезаписывает X-Real-IP")
	flag.Parse()
	var trusted netip.Addr
	if *proxy != "" {
		addr, err := netip.ParseAddr(*proxy)
		if err != nil || addr.Zone() != "" {
			log.Fatal("Укажите один IP-адрес в -trusted-proxy")
		}
		trusted = addr.Unmap()
	}
	pages, err := template.ParseGlob("./ui/html/*.html")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := dbConfig(*dsn)
	if err != nil {
		log.Fatal(err)
	}
	db, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		log.Fatal("Не удалось создать пул PostgreSQL")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := db.Ping(ctx); err != nil {
		log.Printf("База временно недоступна при запуске (%T)", err)
	}
	cancel()
	admin, err := adminConfig()
	if err != nil {
		log.Print("Вход отключён. Укажите PHONEBOOK_ADMIN_PASSWORD или проверьте admin.json.")
	}
	app := &application{
		trustedProxy: trusted, store: &postgresql.Store{DB: db}, pages: pages, secure: *secure,
		username: admin.Login, password: sha256.Sum256([]byte(admin.Pass)),
	}
	srv := http.Server{
		Addr: *addr, Handler: app.routes(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("Запуск на %s, Secure cookie: %t", *addr, *secure)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
