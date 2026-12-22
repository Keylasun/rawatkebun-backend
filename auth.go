package main

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_]{3,30}$`)
	emailRegex    = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

type RegisterRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
}

type JWTClaims struct {
	UserID   uint64 `json:"user_id"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

func registerHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req RegisterRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Format JSON tidak valid",
				"errors":  nil,
			})
			return
		}

		username := strings.TrimSpace(req.Username)
		email := strings.ToLower(strings.TrimSpace(req.Email))
		fullName := strings.TrimSpace(req.FullName)

		errs := map[string]string{}
		if username == "" {
			errs["username"] = "Username wajib diisi"
		} else if !usernameRegex.MatchString(username) {
			errs["username"] = "Username 3-30 karakter (huruf, angka, atau _), tanpa spasi"
		}

		if email == "" {
			errs["email"] = "Email wajib diisi"
		} else if len(email) > 100 || !emailRegex.MatchString(email) {
			errs["email"] = "Format email tidak valid atau melebihi 100 karakter"
		}

		nameLen := utf8.RuneCountInString(fullName)
		if fullName == "" {
			errs["full_name"] = "Nama lengkap wajib diisi"
		} else if nameLen < 2 || nameLen > 100 {
			errs["full_name"] = "Nama lengkap harus 2-100 karakter"
		}

		if req.Password == "" {
			errs["password"] = "Password wajib diisi"
		} else if len(req.Password) < 6 {
			errs["password"] = "Password minimal 6 karakter"
		}

		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Validasi gagal",
				"errors":  errs,
			})
			return
		}

		var existing User
		err := db.Where("username = ? OR email = ?", username, email).First(&existing).Error
		if err == nil {
			msg := "Username sudah digunakan"
			if strings.EqualFold(existing.Email, email) {
				msg = "Email sudah digunakan"
			}
			c.JSON(http.StatusConflict, gin.H{
				"status":  http.StatusConflict,
				"message": msg,
				"errors":  nil,
			})
			return
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Terjadi gangguan pada server",
				"errors":  nil,
			})
			return
		}

		hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal memproses password",
				"errors":  nil,
			})
			return
		}

		user := User{
			Username:     username,
			Email:        email,
			PasswordHash: string(hashed),
			FullName:     fullName,
		}
		if err := db.Create(&user).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal menyimpan akun baru",
				"errors":  nil,
			})
			return
		}

		c.JSON(http.StatusCreated, gin.H{
			"status":  http.StatusCreated,
			"message": "Registrasi berhasil",
			"data": gin.H{
				"id":        user.ID,
				"username":  user.Username,
				"email":     user.Email,
				"full_name": user.FullName,
			},
		})
	}
}

func loginHandler(db *gorm.DB, jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req LoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Format JSON tidak valid",
				"errors":  nil,
			})
			return
		}

		identifier := strings.TrimSpace(req.Identifier)
		errs := map[string]string{}
		if identifier == "" {
			errs["identifier"] = "Username atau email wajib diisi"
		} else if utf8.RuneCountInString(identifier) < 3 {
			errs["identifier"] = "Minimal 3 karakter"
		}
		if req.Password == "" {
			errs["password"] = "Password wajib diisi"
		}
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Validasi gagal",
				"errors":  errs,
			})
			return
		}

		var user User
		err := db.Where("username = ? OR email = ?", identifier, strings.ToLower(identifier)).First(&user).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusUnauthorized, gin.H{
					"status":  http.StatusUnauthorized,
					"message": "Username/email atau password salah.",
					"errors":  nil,
				})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Terjadi gangguan pada server",
				"errors":  nil,
			})
			return
		}

		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"status":  http.StatusUnauthorized,
				"message": "Username/email atau password salah.",
				"errors":  nil,
			})
			return
		}

		hours, err := strconv.Atoi(getEnv("JWT_EXPIRES_HOURS", "168"))
		if err != nil || hours <= 0 {
			hours = 168
		}

		now := time.Now()
		claims := JWTClaims{
			UserID:   user.ID,
			Username: user.Username,
			RegisteredClaims: jwt.RegisteredClaims{
				IssuedAt:  jwt.NewNumericDate(now),
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(hours) * time.Hour)),
			},
		}

		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		tokenString, err := token.SignedString([]byte(jwtSecret))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal membuat token",
				"errors":  nil,
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Login berhasil",
			"data": gin.H{
				"token": tokenString,
				"user": gin.H{
					"id":        user.ID,
					"username":  user.Username,
					"email":     user.Email,
					"full_name": user.FullName,
				},
			},
		})
	}
}