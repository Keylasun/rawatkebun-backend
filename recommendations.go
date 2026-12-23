package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type PlantCatalogItem struct {
	Nama              string `json:"nama"`
	JenisTanaman      string `json:"jenis_tanaman"`
	IntervalSaranHari int    `json:"interval_saran_hari"`
	FotoPreset        string `json:"foto_preset"`
	Ringkasan         string `json:"ringkasan"`
}

func getPlantCatalog() []PlantCatalogItem {
	return []PlantCatalogItem{
		{
			Nama:              "Monstera Deliciosa",
			JenisTanaman:      "Indoor",
			IntervalSaranHari: 4,
			FotoPreset:        "preset:indoor",
			Ringkasan:         "Tanaman daun hias populer yang menyukai cahaya tidak langsung dan media poros.",
		},
		{
			Nama:              "Lidah Mertua",
			JenisTanaman:      "Indoor",
			IntervalSaranHari: 7,
			FotoPreset:        "preset:indoor",
			Ringkasan:         "Sangat tahan banting, penyaring udara alami, tidak suka media terlalu basah.",
		},
		{
			Nama:              "Sirih Gading",
			JenisTanaman:      "Indoor",
			IntervalSaranHari: 3,
			FotoPreset:        "preset:indoor",
			Ringkasan:         "Tanaman rambat indoor yang adaptif terhadap ruangan minim cahaya.",
		},
		{
			Nama:              "Melati Putih",
			JenisTanaman:      "Outdoor",
			IntervalSaranHari: 2,
			FotoPreset:        "preset:outdoor",
			Ringkasan:         "Tanaman berbunga harum yang membutuhkan sinar matahari penuh minimal 5 jam/hari.",
		},
		{
			Nama:              "Mawar Taman",
			JenisTanaman:      "Outdoor",
			IntervalSaranHari: 2,
			FotoPreset:        "preset:outdoor",
			Ringkasan:         "Menyukai udara terbuka, sinar matahari pagi, dan pemangkasan rutin.",
		},
		{
			Nama:              "Cabai Rawit",
			JenisTanaman:      "Outdoor",
			IntervalSaranHari: 2,
			FotoPreset:        "preset:outdoor",
			Ringkasan:         "Tanaman produktif outdoor yang perlu air konsisten dan pupuk kalium saat berbunga.",
		},
		{
			Nama:              "Selada Keriting",
			JenisTanaman:      "Hidroponik",
			IntervalSaranHari: 2,
			FotoPreset:        "preset:hidroponik",
			Ringkasan:         "Sayuran hidroponik cepat panen dengan nutrisi AB Mix 600–800 ppm.",
		},
		{
			Nama:              "Pakcoy Hidroponik",
			JenisTanaman:      "Hidroponik",
			IntervalSaranHari: 2,
			FotoPreset:        "preset:hidroponik",
			Ringkasan:         "Tumbuh optimal di sistem NFT/wick dengan pH air 5.8–6.5.",
		},
	}
}

func buildCareRecommendation(p Plant, selisihHari int) CareRecommendation {
	namaLower := strings.ToLower(p.NamaTanaman)

	var cahaya, penyiraman, pemupukan, mediaTanam, ringkasan string
	var intervalSaran int
	checklist := make([]string, 0, 5)

	switch p.JenisTanaman {
	case "Indoor":
		cahaya = "Cahaya terang tidak langsung (dekat jendela ber tirai tipis), hindari terik siang langsung."
		penyiraman = fmt.Sprintf("Siram setiap %d hari sekali saat 2–3 cm lapisan atas tanah mulai terasa kering.", maxInt(p.IntervalSiramHari, 3))
		pemupukan = "Pupuk cair organik / NPK seimbang dosis setengah setiap 3–4 minggu sekali."
		mediaTanam = "Campuran tanah subur, sekam bakar, perlite/cocopeat (2:1:1) agar drainase lancar."
		intervalSaran = 4
		ringkasan = "Fokus perawatan Indoor adalah menjaga sirkulasi udara dan mencegah akar tergenang air."
	case "Outdoor":
		cahaya = "Sinar matahari langsung 4–6 jam per hari (ideal sinar pagi hingga menjelang siang)."
		penyiraman = fmt.Sprintf("Siram pagi atau sore setiap %d hari; tingkatkan frekuensi saat cuaca sangat terik.", maxInt(p.IntervalSiramHari, 1))
		pemupukan = "Pupuk kompos atau NPK seimbang setiap 2 minggu sekali untuk mendukung pertumbuhan dan bunga."
		mediaTanam = "Tanah gembur kaya humus + kompos + sekam mentah dengan lubang drainase pot terbuka."
		intervalSaran = 2
		ringkasan = "Fokus perawatan Outdoor adalah menjaga kelembapan media saat terik dan kontrol hama daun."
	case "Hidroponik":
		cahaya = "Cahaya matahari pagi 5–6 jam atau grow light spektrum penuh 12–14 jam/hari."
		penyiraman = fmt.Sprintf("Cek tinggi larutan nutrisi & sirkulasi air tiap %d hari; jaga suhu air tetap sejuk.", maxInt(p.IntervalSiramHari, 1))
		pemupukan = "Gunakan larutan AB Mix sesuai fase tumbuh (600–1000 ppm) dengan pH ideal 5.8–6.5."
		mediaTanam = "Rockwool, hydroton, atau cocopeat bersih bebas lumut dengan aerasi oksigen cukup."
		intervalSaran = 2
		ringkasan = "Fokus perawatan Hidroponik adalah kestabilan pH, kepekatan nutrisi (PPM), dan kebersihan tandon."
	default:
		cahaya = "Cahaya cukup sesuai kebutuhan lokasi tanam."
		penyiraman = fmt.Sprintf("Siram rutin setiap %d hari sekali.", maxInt(p.IntervalSiramHari, 2))
		pemupukan = "Berikan pupuk seimbang setiap 2–4 minggu."
		mediaTanam = "Media tanam gembur dengan drainase baik."
		intervalSaran = 3
		ringkasan = "Pantau kelembapan media dan kondisi daun secara berkala."
	}

	// Spesialisasi berdasarkan nama tanaman populer
	switch {
	case strings.Contains(namaLower, "monstera") || strings.Contains(namaLower, "philodendron"):
		cahaya = "Cahaya terang tidak langsung; putar pot seminggu sekali agar pertumbuhan daun seimbang."
		penyiraman = "Siram saat 3 cm bagian atas tanah kering (±4 hari sekali); lap debu pada daun dengan kain lembap."
		intervalSaran = 4
		ringkasan = "Monstera menyukai kelembapan sedang (50–70%) dan turus lumut untuk menopang batang."
	case strings.Contains(namaLower, "lidah mertua") || strings.Contains(namaLower, "sansevieria") || strings.Contains(namaLower, "kaktus") || strings.Contains(namaLower, "sukulen"):
		cahaya = "Tahan cahaya redup hingga terang tidak langsung; pertumbuhan paling cepat di cahaya terang."
		penyiraman = "Siram hemat tiap 7–10 hari sekali. Pastikan tanah benar-benar kering sebelum disiram ulang."
		mediaTanam = "Media sangat poros (pasir malang, sekam bakar, perlite, sedikit tanah)."
		intervalSaran = 7
		ringkasan = "Hindari overwatering! Penyebab utama masalah pada sukulen/Lidah Mertua adalah busuk akar."
	case strings.Contains(namaLower, "selada") || strings.Contains(namaLower, "pakcoy") || strings.Contains(namaLower, "kangkung") || strings.Contains(namaLower, "bayam"):
		pemupukan = "Larutan nutrisi AB Mix sayuran daun (700–900 ppm, pH 6.0). Tambah air baku jika berkurang."
		intervalSaran = 2
		ringkasan = "Periksa tandon nutrisi setiap 2 hari agar akar tidak kekeringan dan terbebas dari lumut."
	case strings.Contains(namaLower, "melati") || strings.Contains(namaLower, "mawar") || strings.Contains(namaLower, "anggrek"):
		pemupukan = "Pupuk tinggi fosfor & kalium (NPK buah/bunga) setiap 2 minggu untuk merangsang kuncup."
		intervalSaran = 2
		ringkasan = "Pangkas bunga layu dan ranting kering secara rutin untuk memicu tunas bunga baru."
	}

	var penangananKondisi string
	switch p.KondisiTanaman {
	case "Sehat":
		penangananKondisi = "Tanaman dalam kondisi prima. Pertahankan rutinitas siram dan cek bagian bawah daun seminggu sekali."
		checklist = append(checklist,
			"Periksa kelembapan media sebelum menyiram",
			"Bersihkan gulma atau daun kering di sekitar pot",
			"Putar arah pot agar cahaya merata ke seluruh tajuk",
		)
	case "Perlu Pupuk":
		penangananKondisi = "Daun tampak pucat atau pertumbuhan melambat. Segera berikan nutrisi/pupuk dosis terukur setelah penyiraman."
		checklist = append(checklist,
			"Siram media terlebih dahulu sebelum memberi pupuk cair",
			"Berikan pupuk sesuai dosis anjuran (jangan berlebihan)",
			"Amati warna daun baru dalam 5–7 hari ke depan",
			"Ubah kondisi menjadi Sehat bila tunas segar mulai muncul",
		)
	case "Sakit":
		penangananKondisi = "Pisahkan sementara dari tanaman lain. Pangkas bagian daun yang busuk/bercak, perbaiki sirkulasi udara, dan cek akar."
		checklist = append(checklist,
			"Karantina tanaman dari koleksi sehat di sekitarnya",
			"Pangkas daun menguning/bercak dengan gunting steril",
			"Periksa bagian bawah daun dari hama kutu putih/tungau",
			"Kurangi penyiraman jika media terlalu basah atau lembap",
		)
	default:
		penangananKondisi = "Pantau kondisi daun, batang, dan kelembapan media setiap beberapa hari."
		checklist = append(checklist, "Cek kelembapan media", "Pastikan pencahayaan sesuai jenis")
	}

	if selisihHari < 0 {
		checklist = append([]string{fmt.Sprintf("Prioritas: siram sekarang (terlambat %d hari)", -selisihHari)}, checklist...)
	} else if selisihHari == 0 {
		checklist = append([]string{"Jadwal hari ini: lakukan penyiraman dan catat kondisinya"}, checklist...)
	}

	return CareRecommendation{
		Ringkasan:         ringkasan,
		Cahaya:            cahaya,
		Penyiraman:        penyiraman,
		Pemupukan:         pemupukan,
		MediaTanam:        mediaTanam,
		PenangananKondisi: penangananKondisi,
		IntervalSaranHari: intervalSaran,
		Checklist:         checklist,
	}
}

func plantRecommendationsHandler(db *gorm.DB) gin.HandlerFunc {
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
				"message": "Gagal mengambil data tanaman",
				"errors":  nil,
			})
			return
		}

		resp := toPlantResponse(plant)
		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Berhasil mengambil rekomendasi perawatan tanaman",
			"data": gin.H{
				"plant_id":     resp.ID,
				"nama_tanaman": resp.NamaTanaman,
				"rekomendasi":  resp.RekomendasiPerawatan,
			},
		})
	}
}

func catalogRecommendationsHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Berhasil mengambil katalog rekomendasi tanaman",
			"data":    getPlantCatalog(),
		})
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
