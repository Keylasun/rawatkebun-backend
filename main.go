package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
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
		log.Fatal("JWT_SECRET wajib diisi di file .env")
	}

	dbHost := getEnv("DB_HOST", "127.0.0.1")
	dbPort := getEnv("DB_PORT", "3306")
	dbUser := getEnv("DB_USER", "root")
	dbPass := os.Getenv("DB_PASSWORD")
	dbName := getEnv("DB_NAME", "rawatkebun")

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		dbUser, dbPass, dbHost, dbPort, dbName,
	)

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Gagal terhubung ke database MySQL: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("Gagal mendapatkan instance SQL DB: %v", err)
	}

	port := getEnv("PORT", "8080")
	r := gin.Default()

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
				"database": dbStatus,
				"time_wib": time.Now().Format("2006-01-02 15:04:05"),
			},
		})
	})

	auth := r.Group("/api/auth")
	{
		auth.POST("/register", registerHandler(db))
		auth.POST("/login", loginHandler(db, jwtSecret))
	}

	plants := r.Group("/api/plants")
	plants.Use(authMiddleware(jwtSecret))
	{
		plants.GET("", listPlantsHandler(db))
		plants.GET("/:id", getPlantHandler(db))
		plants.POST("", createPlantHandler(db))
		plants.PUT("/:id", updatePlantHandler(db))
		plants.PATCH("/:id/water", waterPlantHandler(db))
		plants.DELETE("/:id", deletePlantHandler(db))
	}

	log.Printf("Server berjalan di http://localhost:%s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("Gagal menjalankan server: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}