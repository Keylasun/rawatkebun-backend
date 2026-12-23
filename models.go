package main

import "time"

type User struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Username     string    `gorm:"size:50;uniqueIndex;not null" json:"username"`
	Email        string    `gorm:"size:100;uniqueIndex;not null" json:"email"`
	PasswordHash string    `gorm:"size:255;not null" json:"-"`
	FullName     string    `gorm:"size:100;not null" json:"full_name"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (User) TableName() string {
	return "users"
}

type Plant struct {
	ID                    uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID                uint64    `gorm:"not null;index" json:"user_id"`
	NamaTanaman           string    `gorm:"size:100;not null" json:"nama_tanaman"`
	JenisTanaman          string    `gorm:"type:enum('Indoor','Outdoor','Hidroponik');not null" json:"jenis_tanaman"`
	TanggalTanam          time.Time `gorm:"type:date;not null" json:"tanggal_tanam"`
	IntervalSiramHari     int       `gorm:"not null" json:"interval_siram_hari"`
	TerakhirDisiram       time.Time `gorm:"type:date;not null" json:"terakhir_disiram"`
	KondisiTanaman        string    `gorm:"type:enum('Sehat','Perlu Pupuk','Sakit');not null" json:"kondisi_tanaman"`
	CatatanPerawatan      *string   `gorm:"type:text" json:"catatan_perawatan"`
	FotoURL               *string   `gorm:"type:mediumtext" json:"foto_url"`
	GoogleCalendarEventID *string   `gorm:"size:255" json:"google_calendar_event_id"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

func (Plant) TableName() string {
	return "plants"
}

type CareRecommendation struct {
	Ringkasan         string   `json:"ringkasan"`
	Cahaya            string   `json:"cahaya"`
	Penyiraman        string   `json:"penyiraman"`
	Pemupukan         string   `json:"pemupukan"`
	MediaTanam        string   `json:"media_tanam"`
	PenangananKondisi string   `json:"penanganan_kondisi"`
	IntervalSaranHari int      `json:"interval_saran_hari"`
	Checklist         []string `json:"checklist"`
}

type PlantResponse struct {
	ID                    uint64             `json:"id"`
	UserID                uint64             `json:"user_id"`
	NamaTanaman           string             `json:"nama_tanaman"`
	JenisTanaman          string             `json:"jenis_tanaman"`
	TanggalTanam          string             `json:"tanggal_tanam"`
	IntervalSiramHari     int                `json:"interval_siram_hari"`
	TerakhirDisiram       string             `json:"terakhir_disiram"`
	JadwalSiramBerikutnya string             `json:"jadwal_siram_berikutnya"`
	SelisihHari           int                `json:"selisih_hari"`
	KondisiTanaman        string             `json:"kondisi_tanaman"`
	CatatanPerawatan      *string            `json:"catatan_perawatan"`
	FotoURL               *string            `json:"foto_url"`
	GoogleCalendarEventID *string            `json:"google_calendar_event_id"`
	RekomendasiPerawatan  CareRecommendation `json:"rekomendasi_perawatan"`
	CreatedAt             time.Time          `json:"created_at"`
	UpdatedAt             time.Time          `json:"updated_at"`
}
