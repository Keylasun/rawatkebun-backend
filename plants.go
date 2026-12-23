package main

import (
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var (
	validJenis = map[string]bool{
		"Indoor":     true,
		"Outdoor":    true,
		"Hidroponik": true,
	}
	validKondisi = map[string]bool{
		"Sehat":       true,
		"Perlu Pupuk": true,
		"Sakit":       true,
	}
)

type PlantRequest struct {
	NamaTanaman           string  `json:"nama_tanaman"`
	JenisTanaman          string  `json:"jenis_tanaman"`
	TanggalTanam          string  `json:"tanggal_tanam"`
	IntervalSiramHari     *int    `json:"interval_siram_hari"`
	TerakhirDisiram       string  `json:"terakhir_disiram"`
	KondisiTanaman        string  `json:"kondisi_tanaman"`
	CatatanPerawatan      *string `json:"catatan_perawatan"`
	FotoURL               *string `json:"foto_url"`
	GoogleCalendarEventID *string `json:"google_calendar_event_id"`
}

type WaterRequest struct {
	Tanggal string `json:"tanggal"`
}

type CalendarSyncRequest struct {
	EventID *string `json:"event_id"`
}

type validatedPlant struct {
	NamaTanaman           string
	JenisTanaman          string
	TanggalTanam          time.Time
	IntervalSiramHari     int
	TerakhirDisiram       time.Time
	KondisiTanaman        string
	CatatanPerawatan      *string
	FotoURL               *string
	GoogleCalendarEventID *string
}

func todayWIB() time.Time {
	now := time.Now().In(time.Local)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
}

func normalizeDate(t time.Time) time.Time {
	lt := t.In(time.Local)
	return time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, time.Local)
}

func parseDateWIB(s string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", strings.TrimSpace(s), time.Local)
}

func getUserID(c *gin.Context) (uint64, bool) {
	val, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"status":  http.StatusUnauthorized,
			"message": "Token tidak valid atau sesi telah berakhir",
			"errors":  nil,
		})
		return 0, false
	}
	userID, ok := val.(uint64)
	if !ok || userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"status":  http.StatusUnauthorized,
			"message": "Token tidak valid atau sesi telah berakhir",
			"errors":  nil,
		})
		return 0, false
	}
	return userID, true
}

func parsePlantID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  http.StatusBadRequest,
			"message": "ID tanaman tidak valid",
			"errors":  nil,
		})
		return 0, false
	}
	return id, true
}

func defaultPhotoForJenis(jenis string) string {
	switch jenis {
	case "Outdoor":
		return "preset:outdoor"
	case "Hidroponik":
		return "preset:hidroponik"
	default:
		return "preset:indoor"
	}
}

func toPlantResponse(p Plant) PlantResponse {
	tanamDate := normalizeDate(p.TanggalTanam)
	terakhirDate := normalizeDate(p.TerakhirDisiram)
	nextDate := terakhirDate.AddDate(0, 0, p.IntervalSiramHari)
	today := todayWIB()
	selisih := int(math.Round(nextDate.Sub(today).Hours() / 24))

	foto := p.FotoURL
	if foto == nil || strings.TrimSpace(*foto) == "" {
		def := defaultPhotoForJenis(p.JenisTanaman)
		foto = &def
	}

	return PlantResponse{
		ID:                    p.ID,
		UserID:                p.UserID,
		NamaTanaman:           p.NamaTanaman,
		JenisTanaman:          p.JenisTanaman,
		TanggalTanam:          tanamDate.Format("2006-01-02"),
		IntervalSiramHari:     p.IntervalSiramHari,
		TerakhirDisiram:       terakhirDate.Format("2006-01-02"),
		JadwalSiramBerikutnya: nextDate.Format("2006-01-02"),
		SelisihHari:           selisih,
		KondisiTanaman:        p.KondisiTanaman,
		CatatanPerawatan:      p.CatatanPerawatan,
		FotoURL:               foto,
		GoogleCalendarEventID: p.GoogleCalendarEventID,
		RekomendasiPerawatan:  buildCareRecommendation(p, selisih),
		CreatedAt:             p.CreatedAt,
		UpdatedAt:             p.UpdatedAt,
	}
}

func validatePlantRequest(req PlantRequest, isCreate bool) (validatedPlant, map[string]string) {
	errs := map[string]string{}
	today := todayWIB()
	var out validatedPlant

	nama := strings.TrimSpace(req.NamaTanaman)
	namaLen := utf8.RuneCountInString(nama)
	if nama == "" {
		errs["nama_tanaman"] = "Nama tanaman wajib diisi"
	} else if namaLen < 2 || namaLen > 100 {
		errs["nama_tanaman"] = "Nama tanaman harus 2-100 karakter"
	}
	out.NamaTanaman = nama

	jenis := strings.TrimSpace(req.JenisTanaman)
	if !validJenis[jenis] {
		errs["jenis_tanaman"] = "Jenis tanaman harus Indoor, Outdoor, atau Hidroponik"
	}
	out.JenisTanaman = jenis

	kondisi := strings.TrimSpace(req.KondisiTanaman)
	if !validKondisi[kondisi] {
		errs["kondisi_tanaman"] = "Kondisi tanaman harus Sehat, Perlu Pupuk, atau Sakit"
	}
	out.KondisiTanaman = kondisi

	var tanamDate time.Time
	tanamOK := false
	tanamRaw := strings.TrimSpace(req.TanggalTanam)
	if tanamRaw == "" {
		errs["tanggal_tanam"] = "Tanggal tanam wajib diisi"
	} else {
		parsed, err := parseDateWIB(tanamRaw)
		if err != nil {
			errs["tanggal_tanam"] = "Format tanggal tanam harus YYYY-MM-DD"
		} else if parsed.After(today) {
			errs["tanggal_tanam"] = "Tanggal tanam tidak boleh melewati hari ini"
		} else {
			tanamDate = parsed
			tanamOK = true
			out.TanggalTanam = tanamDate
		}
	}

	if req.IntervalSiramHari == nil {
		errs["interval_siram_hari"] = "Interval siram wajib diisi"
	} else if *req.IntervalSiramHari < 1 || *req.IntervalSiramHari > 365 {
		errs["interval_siram_hari"] = "Interval siram harus antara 1 sampai 365 hari"
	} else {
		out.IntervalSiramHari = *req.IntervalSiramHari
	}

	terakhirRaw := strings.TrimSpace(req.TerakhirDisiram)
	if terakhirRaw == "" {
		if isCreate {
			out.TerakhirDisiram = today
		} else {
			errs["terakhir_disiram"] = "Tanggal terakhir disiram wajib diisi"
		}
	} else {
		parsed, err := parseDateWIB(terakhirRaw)
		if err != nil {
			errs["terakhir_disiram"] = "Format terakhir disiram harus YYYY-MM-DD"
		} else if parsed.After(today) {
			errs["terakhir_disiram"] = "Tanggal terakhir disiram tidak boleh melewati hari ini"
		} else if tanamOK && parsed.Before(tanamDate) {
			errs["terakhir_disiram"] = "Tanggal terakhir disiram tidak boleh sebelum tanggal tanam"
		} else {
			out.TerakhirDisiram = parsed
		}
	}

	if req.CatatanPerawatan != nil {
		trimmed := strings.TrimSpace(*req.CatatanPerawatan)
		if utf8.RuneCountInString(trimmed) > 500 {
			errs["catatan_perawatan"] = "Catatan perawatan maksimal 500 karakter"
		} else if trimmed != "" {
			out.CatatanPerawatan = &trimmed
		}
	}

	if req.FotoURL != nil {
		trimmedFoto := strings.TrimSpace(*req.FotoURL)
		if trimmedFoto != "" {
			isPreset := strings.HasPrefix(trimmedFoto, "preset:")
			isHTTP := strings.HasPrefix(trimmedFoto, "https://") || strings.HasPrefix(trimmedFoto, "http://")
			isDataURI := strings.HasPrefix(trimmedFoto, "data:image/")
			if !isPreset && !isHTTP && !isDataURI {
				errs["foto_url"] = "Foto harus berupa preset, URL http(s), atau gambar data URI"
			} else if len(trimmedFoto) > 2*1024*1024 {
				errs["foto_url"] = "Ukuran foto melebihi batas 2 MB"
			} else {
				out.FotoURL = &trimmedFoto
			}
		}
	}
	if out.FotoURL == nil && validJenis[jenis] {
		def := defaultPhotoForJenis(jenis)
		out.FotoURL = &def
	}

	if req.GoogleCalendarEventID != nil {
		trimmedEvent := strings.TrimSpace(*req.GoogleCalendarEventID)
		if len(trimmedEvent) > 255 {
			errs["google_calendar_event_id"] = "ID event kalender terlalu panjang"
		} else if trimmedEvent != "" {
			out.GoogleCalendarEventID = &trimmedEvent
		}
	}

	return out, errs
}

func listPlantsHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := getUserID(c)
		if !ok {
			return
		}

		query := db.Where("user_id = ?", userID)
		if q := strings.TrimSpace(c.Query("q")); q != "" {
			query = query.Where("nama_tanaman LIKE ?", "%"+q+"%")
		}
		if jenis := strings.TrimSpace(c.Query("jenis")); jenis != "" {
			query = query.Where("jenis_tanaman = ?", jenis)
		}
		if kondisi := strings.TrimSpace(c.Query("kondisi")); kondisi != "" {
			query = query.Where("kondisi_tanaman = ?", kondisi)
		}

		var plants []Plant
		if err := query.Order("DATE_ADD(terakhir_disiram, INTERVAL interval_siram_hari DAY) ASC, id ASC").Find(&plants).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal mengambil data tanaman",
				"errors":  nil,
			})
			return
		}

		responses := make([]PlantResponse, 0, len(plants))
		for _, p := range plants {
			responses = append(responses, toPlantResponse(p))
		}

		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Berhasil mengambil daftar tanaman",
			"data":    responses,
		})
	}
}

func getPlantHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := getUserID(c)
		if !ok {
			return
		}
		id, ok := parsePlantID(c)
		if !ok {
			return
		}

		var plant Plant
		err := db.Where("id = ? AND user_id = ?", id, userID).First(&plant).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{
					"status":  http.StatusNotFound,
					"message": "Data tidak ditemukan atau sudah dihapus.",
					"errors":  nil,
				})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal mengambil detail tanaman",
				"errors":  nil,
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Berhasil mengambil detail tanaman",
			"data":    toPlantResponse(plant),
		})
	}
}

func createPlantHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := getUserID(c)
		if !ok {
			return
		}

		var req PlantRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Format JSON tidak valid",
				"errors":  nil,
			})
			return
		}

		data, errs := validatePlantRequest(req, true)
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Validasi gagal",
				"errors":  errs,
			})
			return
		}

		plant := Plant{
			UserID:                userID,
			NamaTanaman:           data.NamaTanaman,
			JenisTanaman:          data.JenisTanaman,
			TanggalTanam:          data.TanggalTanam,
			IntervalSiramHari:     data.IntervalSiramHari,
			TerakhirDisiram:       data.TerakhirDisiram,
			KondisiTanaman:        data.KondisiTanaman,
			CatatanPerawatan:      data.CatatanPerawatan,
			FotoURL:               data.FotoURL,
			GoogleCalendarEventID: data.GoogleCalendarEventID,
		}
		if err := db.Create(&plant).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal menambahkan tanaman",
				"errors":  nil,
			})
			return
		}

		c.JSON(http.StatusCreated, gin.H{
			"status":  http.StatusCreated,
			"message": "Tanaman berhasil ditambahkan",
			"data":    toPlantResponse(plant),
		})
	}
}

func updatePlantHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := getUserID(c)
		if !ok {
			return
		}
		id, ok := parsePlantID(c)
		if !ok {
			return
		}

		var plant Plant
		err := db.Where("id = ? AND user_id = ?", id, userID).First(&plant).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{
					"status":  http.StatusNotFound,
					"message": "Data tidak ditemukan atau sudah dihapus.",
					"errors":  nil,
				})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal mencari data tanaman",
				"errors":  nil,
			})
			return
		}

		var req PlantRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Format JSON tidak valid",
				"errors":  nil,
			})
			return
		}

		data, errs := validatePlantRequest(req, false)
		if len(errs) > 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Validasi gagal",
				"errors":  errs,
			})
			return
		}

		plant.NamaTanaman = data.NamaTanaman
		plant.JenisTanaman = data.JenisTanaman
		plant.TanggalTanam = data.TanggalTanam
		plant.IntervalSiramHari = data.IntervalSiramHari
		plant.TerakhirDisiram = data.TerakhirDisiram
		plant.KondisiTanaman = data.KondisiTanaman
		plant.CatatanPerawatan = data.CatatanPerawatan
		plant.FotoURL = data.FotoURL
		if req.GoogleCalendarEventID != nil {
			plant.GoogleCalendarEventID = data.GoogleCalendarEventID
		}

		if err := db.Save(&plant).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal memperbarui tanaman",
				"errors":  nil,
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Tanaman berhasil diperbarui",
			"data":    toPlantResponse(plant),
		})
	}
}

func waterPlantHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := getUserID(c)
		if !ok {
			return
		}
		id, ok := parsePlantID(c)
		if !ok {
			return
		}

		var plant Plant
		err := db.Where("id = ? AND user_id = ?", id, userID).First(&plant).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{
					"status":  http.StatusNotFound,
					"message": "Data tidak ditemukan atau sudah dihapus.",
					"errors":  nil,
				})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal mencari data tanaman",
				"errors":  nil,
			})
			return
		}

		var req WaterRequest
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Format JSON tidak valid",
				"errors":  nil,
			})
			return
		}

		today := todayWIB()
		waterDate := today
		if raw := strings.TrimSpace(req.Tanggal); raw != "" {
			parsed, err := parseDateWIB(raw)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{
					"status":  http.StatusBadRequest,
					"message": "Validasi gagal",
					"errors":  map[string]string{"tanggal": "Format tanggal harus YYYY-MM-DD"},
				})
				return
			}
			if parsed.After(today) {
				c.JSON(http.StatusBadRequest, gin.H{
					"status":  http.StatusBadRequest,
					"message": "Validasi gagal",
					"errors":  map[string]string{"tanggal": "Tanggal siram tidak boleh melewati hari ini"},
				})
				return
			}
			if parsed.Before(normalizeDate(plant.TanggalTanam)) {
				c.JSON(http.StatusBadRequest, gin.H{
					"status":  http.StatusBadRequest,
					"message": "Validasi gagal",
					"errors":  map[string]string{"tanggal": "Tanggal siram tidak boleh sebelum tanggal tanam"},
				})
				return
			}
			waterDate = parsed
		}

		if err := db.Model(&plant).Update("terakhir_disiram", waterDate).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal memperbarui jadwal siram",
				"errors":  nil,
			})
			return
		}
		plant.TerakhirDisiram = waterDate

		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Tanaman berhasil disiram",
			"data":    toPlantResponse(plant),
		})
	}
}

func updatePlantCalendarHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := getUserID(c)
		if !ok {
			return
		}
		id, ok := parsePlantID(c)
		if !ok {
			return
		}

		var plant Plant
		if err := db.Where("id = ? AND user_id = ?", id, userID).First(&plant).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{
					"status":  http.StatusNotFound,
					"message": "Data tidak ditemukan atau sudah dihapus.",
					"errors":  nil,
				})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal mencari data tanaman",
				"errors":  nil,
			})
			return
		}

		var req CalendarSyncRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Format JSON tidak valid",
				"errors":  nil,
			})
			return
		}

		var nextID *string
		if req.EventID != nil {
			trimmed := strings.TrimSpace(*req.EventID)
			if len(trimmed) > 255 {
				c.JSON(http.StatusBadRequest, gin.H{
					"status":  http.StatusBadRequest,
					"message": "Validasi gagal",
					"errors":  map[string]string{"event_id": "ID event kalender maksimal 255 karakter"},
				})
				return
			}
			if trimmed != "" {
				nextID = &trimmed
			}
		}

		if err := db.Model(&plant).Update("google_calendar_event_id", nextID).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal menyimpan status sinkronisasi kalender",
				"errors":  nil,
			})
			return
		}
		plant.GoogleCalendarEventID = nextID

		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Status Google Calendar diperbarui",
			"data":    toPlantResponse(plant),
		})
	}
}

func deletePlantHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := getUserID(c)
		if !ok {
			return
		}
		id, ok := parsePlantID(c)
		if !ok {
			return
		}

		res := db.Where("id = ? AND user_id = ?", id, userID).Delete(&Plant{})
		if res.Error != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal menghapus tanaman",
				"errors":  nil,
			})
			return
		}
		if res.RowsAffected == 0 {
			c.JSON(http.StatusNotFound, gin.H{
				"status":  http.StatusNotFound,
				"message": "Data tidak ditemukan atau sudah dihapus.",
				"errors":  nil,
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Tanaman berhasil dihapus",
			"data":    nil,
		})
	}
}
