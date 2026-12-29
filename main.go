package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("File .env tidak ditemukan, menggunakan environment variable sistem")
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		log.Fatalf("Gagal memuat zona waktu Asia/Jakarta: %v", err)
	}
	time.Local = loc

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Fatal("JWT_SECRET wajib diisi di environment variable atau file .env")
	}

	dsn := buildMySQLDSN()
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Gagal terhubung ke database MySQL: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("Gagal mendapatkan instance SQL DB: %v", err)
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	if err := db.AutoMigrate(&User{}, &Plant{}); err != nil {
		log.Fatalf("Gagal menjalankan AutoMigrate database: %v", err)
	}
	seedDemoData(db)

	port := getEnv("PORT", "8080")
	r := gin.Default()
	r.Use(corsMiddleware())

	r.GET("/health", func(c *gin.Context) {
		dbStatus := "terhubung"
		httpStatus := http.StatusOK
		if err := sqlDB.Ping(); err != nil {
			dbStatus = "gagal terhubung"
			httpStatus = http.StatusServiceUnavailable
		}

		c.JSON(httpStatus, gin.H{
			"status":  httpStatus,
			"message": "Server RawatKebun berjalan",
			"data": gin.H{
				"database":    dbStatus,
				"time_wib":    time.Now().Format("2006-01-02 15:04:05"),
				"ai_provider": aiProviderStatus(),
			},
		})
	})

	auth := r.Group("/api/auth")
	{
		auth.POST("/register", registerHandler(db))
		auth.POST("/login", loginHandler(db, jwtSecret))
	}

	r.GET("/api/recommendations/catalog", catalogRecommendationsHandler())

	plants := r.Group("/api/plants")
	plants.Use(authMiddleware(jwtSecret))
	{
		plants.GET("", listPlantsHandler(db))
		plants.GET("/:id", getPlantHandler(db))
		plants.GET("/:id/recommendations", plantRecommendationsHandler(db))
		plants.POST("", createPlantHandler(db))
		plants.PUT("/:id", updatePlantHandler(db))
		plants.PATCH("/:id/water", waterPlantHandler(db))
		plants.PATCH("/:id/calendar", updatePlantCalendarHandler(db))
		plants.DELETE("/:id", deletePlantHandler(db))
	}

	aiGroup := r.Group("/api/ai")
	aiGroup.Use(authMiddleware(jwtSecret))
	{
		aiGroup.POST("/care-assistant", aiCareAssistantHandler(db))
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("Server berjalan di http://localhost:%s", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Gagal menjalankan server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Menerima sinyal berhenti, menutup server...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("Graceful shutdown gagal: %v", err)
	}
	_ = sqlDB.Close()
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization, Accept")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func buildMySQLDSN() string {
	// Mendukung Railway MYSQL_URL / DATABASE_URL atau variabel MYSQL* / DB_*
	rawURL := firstNonEmpty(os.Getenv("DATABASE_URL"), os.Getenv("MYSQL_URL"))
	if rawURL != "" {
		if parsed, err := url.Parse(rawURL); err == nil && parsed.Host != "" {
			user := ""
			pass := ""
			if parsed.User != nil {
				user = parsed.User.Username()
				pass, _ = parsed.User.Password()
			}
			dbName := strings.TrimPrefix(parsed.Path, "/")
			if dbName == "" {
				dbName = "railway"
			}
			dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
				user, pass, parsed.Host, dbName,
			)
			sslMode := strings.ToUpper(parsed.Query().Get("ssl-mode"))
			if sslMode == "REQUIRED" || sslMode == "VERIFY_CA" || sslMode == "VERIFY_IDENTITY" {
				dsn += "&tls=skip-verify"
			}
			return dsn
		}
	}

	dbHost := firstNonEmpty(os.Getenv("DB_HOST"), os.Getenv("MYSQLHOST"), "127.0.0.1")
	dbPort := firstNonEmpty(os.Getenv("DB_PORT"), os.Getenv("MYSQLPORT"), "3306")
	dbUser := firstNonEmpty(os.Getenv("DB_USER"), os.Getenv("MYSQLUSER"), "root")
	dbPass := firstNonEmpty(os.Getenv("DB_PASSWORD"), os.Getenv("MYSQLPASSWORD"))
	dbName := firstNonEmpty(os.Getenv("DB_NAME"), os.Getenv("MYSQLDATABASE"), "rawatkebun")
	sslMode := strings.ToUpper(strings.TrimSpace(os.Getenv("DB_SSL_MODE")))

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		dbUser, dbPass, dbHost, dbPort, dbName,
	)
	if sslMode == "REQUIRED" || sslMode == "VERIFY_CA" || sslMode == "VERIFY_IDENTITY" {
		dsn += "&tls=skip-verify"
	}
	return dsn
}

func seedDemoData(db *gorm.DB) {
	var demo User
	err := db.Where("username = ?", "demo").First(&demo).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		hashed, hashErr := bcrypt.GenerateFromPassword([]byte("demo123"), bcrypt.DefaultCost)
		if hashErr != nil {
			log.Printf("Gagal hash password demo: %v", hashErr)
			return
		}
		demo = User{
			Username:     "demo",
			Email:        "demo@rawatkebun.id",
			PasswordHash: string(hashed),
			FullName:     "Akun Demo RawatKebun",
		}
		if createErr := db.Create(&demo).Error; createErr != nil {
			log.Printf("Gagal membuat akun demo: %v", createErr)
			return
		}
	} else if err != nil {
		log.Printf("Gagal memeriksa akun demo: %v", err)
		return
	}

	var count int64
	if err := db.Model(&Plant{}).Where("user_id = ?", demo.ID).Count(&count).Error; err != nil || count > 0 {
		return
	}

	today := todayWIB()
	strPtr := func(s string) *string { return &s }

	seedPlants := []Plant{
		{
			UserID:            demo.ID,
			NamaTanaman:       "Monstera Deliciosa",
			JenisTanaman:      "Indoor",
			TanggalTanam:      today.AddDate(0, -2, 0),
			IntervalSiramHari: 4,
			TerakhirDisiram:   today.AddDate(0, 0, -5), // telat 1 hari
			KondisiTanaman:    "Sehat",
			CatatanPerawatan:  strPtr("Taruh dekat jendela dengan cahaya tidak langsung."),
			FotoURL:           strPtr("preset:indoor"),
		},
		{
			UserID:            demo.ID,
			NamaTanaman:       "Lidah Mertua",
			JenisTanaman:      "Indoor",
			TanggalTanam:      today.AddDate(0, -4, 0),
			IntervalSiramHari: 7,
			TerakhirDisiram:   today.AddDate(0, 0, -7), // siram hari ini
			KondisiTanaman:    "Sehat",
			CatatanPerawatan:  strPtr("Jangan siram berlebih agar akar tidak lembap."),
			FotoURL:           strPtr("preset:indoor"),
		},
		{
			UserID:            demo.ID,
			NamaTanaman:       "Selada Keriting",
			JenisTanaman:      "Hidroponik",
			TanggalTanam:      today.AddDate(0, 0, -21),
			IntervalSiramHari: 2,
			TerakhirDisiram:   today.AddDate(0, 0, -1), // 1 hari lagi
			KondisiTanaman:    "Perlu Pupuk",
			CatatanPerawatan:  strPtr("Cek kadar nutrisi AB mix minggu ini (target 800 ppm)."),
			FotoURL:           strPtr("preset:hidroponik"),
		},
		{
			UserID:            demo.ID,
			NamaTanaman:       "Melati Putih",
			JenisTanaman:      "Outdoor",
			TanggalTanam:      today.AddDate(0, -3, -10),
			IntervalSiramHari: 2,
			TerakhirDisiram:   today.AddDate(0, 0, -3), // telat 1 hari
			KondisiTanaman:    "Sakit",
			CatatanPerawatan:  strPtr("Ada bercak di beberapa daun bawah, pangkas ringan."),
			FotoURL:           strPtr("preset:outdoor"),
		},
		{
			UserID:            demo.ID,
			NamaTanaman:       "Pakcoy Hidroponik",
			JenisTanaman:      "Hidroponik",
			TanggalTanam:      today.AddDate(0, 0, -14),
			IntervalSiramHari: 2,
			TerakhirDisiram:   today, // 2 hari lagi
			KondisiTanaman:    "Sehat",
			CatatanPerawatan:  strPtr("pH air stabil di 6.1, daun hijau segar."),
			FotoURL:           strPtr("preset:hidroponik"),
		},
		{
			UserID:            demo.ID,
			NamaTanaman:       "Mawar Taman",
			JenisTanaman:      "Outdoor",
			TanggalTanam:      today.AddDate(0, -1, -5),
			IntervalSiramHari: 3,
			TerakhirDisiram:   today.AddDate(0, 0, -1), // 2 hari lagi
			KondisiTanaman:    "Perlu Pupuk",
			CatatanPerawatan:  strPtr("Siapkan pupuk NPK bunga di akhir pekan."),
			FotoURL:           strPtr("preset:outdoor"),
		},
	}

	if err := db.Create(&seedPlants).Error; err != nil {
		log.Printf("Gagal membuat seed tanaman demo: %v", err)
	}
}

func aiProviderStatus() string {
	if strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) != "" {
		return "gemini-ai"
	}
	return "smart-botanical-engine"
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
