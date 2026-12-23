package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AICareRequest struct {
	Question string  `json:"question"`
	PlantID  *uint64 `json:"plant_id"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiRequest struct {
	Contents []geminiContent `json:"contents"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

func aiCareAssistantHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := getUserID(c)
		if !ok {
			return
		}

		var req AICareRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Format JSON tidak valid",
				"errors":  nil,
			})
			return
		}

		question := strings.TrimSpace(req.Question)
		qLen := utf8.RuneCountInString(question)
		if question == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Validasi gagal",
				"errors":  map[string]string{"question": "Pertanyaan wajib diisi"},
			})
			return
		}
		if qLen < 3 || qLen > 500 {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  http.StatusBadRequest,
				"message": "Validasi gagal",
				"errors":  map[string]string{"question": "Pertanyaan harus 3-500 karakter"},
			})
			return
		}

		var plants []Plant
		if err := db.Where("user_id = ?", userID).Order("id ASC").Find(&plants).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  http.StatusInternalServerError,
				"message": "Gagal memuat data kebun pengguna",
				"errors":  nil,
			})
			return
		}

		var focusPlant *Plant
		if req.PlantID != nil && *req.PlantID > 0 {
			for i := range plants {
				if plants[i].ID == *req.PlantID {
					focusPlant = &plants[i]
					break
				}
			}
			if focusPlant == nil {
				c.JSON(http.StatusNotFound, gin.H{
					"status":  http.StatusNotFound,
					"message": "Tanaman fokus tidak ditemukan",
					"errors":  nil,
				})
				return
			}
		}

		apiKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
		if apiKey != "" {
			if reply, err := callGeminiAPI(apiKey, question, plants, focusPlant); err == nil && reply != "" {
				c.JSON(http.StatusOK, gin.H{
					"status":  http.StatusOK,
					"message": "Berhasil mendapatkan jawaban Asisten AI",
					"data": gin.H{
						"reply":             reply,
						"source":            "gemini-ai",
						"suggested_prompts": buildSuggestedPrompts(focusPlant),
					},
				})
				return
			}
		}

		reply := buildSmartFallbackReply(question, plants, focusPlant)
		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusOK,
			"message": "Berhasil mendapatkan jawaban Asisten Kebun",
			"data": gin.H{
				"reply":             reply,
				"source":            "smart-botanical-engine",
				"suggested_prompts": buildSuggestedPrompts(focusPlant),
			},
		})
	}
}

func callGeminiAPI(apiKey, question string, plants []Plant, focusPlant *Plant) (string, error) {
	var contextBuilder strings.Builder
	contextBuilder.WriteString("Kamu adalah Asisten Kebun AI untuk aplikasi RawatKebun. Jawab dalam bahasa Indonesia yang ramah, ringkas, terstruktur (poin-poin jelas), dan praktis untuk penghobi tanaman di Indonesia.\n")

	if focusPlant != nil {
		resp := toPlantResponse(*focusPlant)
		contextBuilder.WriteString(fmt.Sprintf(
			"Tanaman yang sedang dibahas: %s (Jenis: %s, Kondisi: %s, Interval siram: %d hari, Jadwal siram berikutnya: %s, Selisih hari: %d, Catatan: %s).\n",
			resp.NamaTanaman, resp.JenisTanaman, resp.KondisiTanaman, resp.IntervalSiramHari, resp.JadwalSiramBerikutnya, resp.SelisihHari, safeStr(resp.CatatanPerawatan),
		))
	} else if len(plants) > 0 {
		contextBuilder.WriteString("Ringkasan koleksi kebun pengguna:\n")
		for _, p := range plants {
			resp := toPlantResponse(p)
			contextBuilder.WriteString(fmt.Sprintf(
				"- %s (%s, kondisi: %s, siram tiap %d hari, selisih jadwal: %d hari)\n",
				resp.NamaTanaman, resp.JenisTanaman, resp.KondisiTanaman, resp.IntervalSiramHari, resp.SelisihHari,
			))
		}
	}

	contextBuilder.WriteString("\nPertanyaan pengguna: " + question)

	payload := geminiRequest{
		Contents: []geminiContent{
			{
				Parts: []geminiPart{
					{Text: contextBuilder.String()},
				},
			},
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	url := "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:generateContent?key=" + apiKey
	client := &http.Client{Timeout: 12 * time.Second}
	httpReq, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("gemini status %d", resp.StatusCode)
	}

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var parsed geminiResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty gemini response")
	}

	return strings.TrimSpace(parsed.Candidates[0].Content.Parts[0].Text), nil
}

func buildSmartFallbackReply(question string, plants []Plant, focusPlant *Plant) string {
	q := strings.ToLower(question)

	if focusPlant != nil {
		resp := toPlantResponse(*focusPlant)
		rec := resp.RekomendasiPerawatan
		switch {
		case strings.Contains(q, "kuning") || strings.Contains(q, "layu") || strings.Contains(q, "sakit") || strings.Contains(q, "bercak") || strings.Contains(q, "hama"):
			return fmt.Sprintf(
				"Analisis untuk %s (%s — kondisi: %s):\n\n"+
					"1. Kemungkinan penyebab: kelebihan/kekurangan air, kurang cahaya, atau serangan jamur/hama di balik daun.\n"+
					"2. Penanganan cepat: %s\n"+
					"3. Penyiraman ideal: %s\n"+
					"4. Checklist langkah:\n- %s",
				resp.NamaTanaman, resp.JenisTanaman, resp.KondisiTanaman,
				rec.PenangananKondisi, rec.Penyiraman, strings.Join(rec.Checklist, "\n- "),
			)
		case strings.Contains(q, "pupuk") || strings.Contains(q, "nutrisi") || strings.Contains(q, "subur"):
			return fmt.Sprintf(
				"Panduan Pemupukan untuk %s (%s):\n\n"+
					"• Rekomendasi pupuk: %s\n"+
					"• Media tanam: %s\n"+
					"• Catatan kondisi saat ini (%s): %s",
				resp.NamaTanaman, resp.JenisTanaman,
				rec.Pemupukan, rec.MediaTanam, resp.KondisiTanaman, rec.PenangananKondisi,
			)
		case strings.Contains(q, "siram") || strings.Contains(q, "air") || strings.Contains(q, "jadwal"):
			statusJadwal := fmt.Sprintf("jadwal berikutnya %s (%d hari lagi)", resp.JadwalSiramBerikutnya, resp.SelisihHari)
			if resp.SelisihHari < 0 {
				statusJadwal = fmt.Sprintf("terlambat %d hari sejak %s", -resp.SelisihHari, resp.JadwalSiramBerikutnya)
			} else if resp.SelisihHari == 0 {
				statusJadwal = "jatuh tempo hari ini!"
			}
			return fmt.Sprintf(
				"Jadwal Siram %s:\n\n"+
					"• Status saat ini: %s\n"+
					"• Interval terpasang: setiap %d hari (saran optimal: %d hari)\n"+
					"• Tips: %s\n"+
					"• Kamu juga bisa tekan tombol 'Google Calendar' di detail tanaman agar pengingat siram masuk kalendermu.",
				resp.NamaTanaman, statusJadwal, resp.IntervalSiramHari, rec.IntervalSaranHari, rec.Penyiraman,
			)
		default:
			return fmt.Sprintf(
				"Rekomendasi Perawatan Lengkap — %s (%s):\n\n"+
					"• Ringkasan: %s\n"+
					"• Pencahayaan: %s\n"+
					"• Penyiraman: %s\n"+
					"• Pemupukan: %s\n"+
					"• Media tanam: %s\n"+
					"• Kondisi (%s): %s",
				resp.NamaTanaman, resp.JenisTanaman,
				rec.Ringkasan, rec.Cahaya, rec.Penyiraman, rec.Pemupukan, rec.MediaTanam,
				resp.KondisiTanaman, rec.PenangananKondisi,
			)
		}
	}

	// Analisis kebun menyeluruh
	var dueNames []string
	var attentionNames []string
	for _, p := range plants {
		resp := toPlantResponse(p)
		if resp.SelisihHari <= 0 {
			dueNames = append(dueNames, fmt.Sprintf("%s (%s)", resp.NamaTanaman, formatDueText(resp.SelisihHari)))
		}
		if resp.KondisiTanaman != "Sehat" {
			attentionNames = append(attentionNames, fmt.Sprintf("%s (%s)", resp.NamaTanaman, resp.KondisiTanaman))
		}
	}

	if strings.Contains(q, "analisis") || strings.Contains(q, "kebun") || strings.Contains(q, "ringkas") || strings.Contains(q, "hari ini") {
		if len(plants) == 0 {
			return "Kebunmu masih kosong nih! Tambahkan tanaman pertamamu lewat tombol '+' di tab Kebun, lalu aku siap bantu analisis jadwal siram dan rekomendasinya."
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Ringkasan Analisis Kebunmu (%d tanaman):\n\n", len(plants)))
		if len(dueNames) > 0 {
			sb.WriteString("• Perlu disiram segera: " + strings.Join(dueNames, ", ") + ".\n")
		} else {
			sb.WriteString("• Semua jadwal siram aman hari ini!\n")
		}
		if len(attentionNames) > 0 {
			sb.WriteString("• Butuh perhatian khusus: " + strings.Join(attentionNames, ", ") + ".\n")
		} else {
			sb.WriteString("• Semua tanaman berstatus Sehat.\n")
		}
		sb.WriteString("\nTips: Ketuk ikon kalender pada tanaman yang mendesak agar tersinkron ke Google Calendar!")
		return sb.String()
	}

	if strings.Contains(q, "kuning") || strings.Contains(q, "layu") || strings.Contains(q, "busuk") {
		return "Penyebab umum daun menguning atau layu:\n\n" +
			"1. Overwatering (terlalu sering disiram): cek apakah tanah masih basah di kedalaman 2–3 cm dan pastikan lubang pot tidak tersumbat.\n" +
			"2. Kekurangan nutrisi (nitrogen/magnesium): berikan pupuk cair seimbang dosis ringan.\n" +
			"3. Cahaya kurang sesuai: tanaman Indoor cukup cahaya terang tak langsung, sedangkan Outdoor butuh matahari pagi 4–6 jam.\n\n" +
			"Buka detail tanaman terkait untuk melihat checklist penanganan spesifiknya."
	}

	if strings.Contains(q, "hidroponik") || strings.Contains(q, "ab mix") || strings.Contains(q, "ppm") {
		return "Tips Perawatan Hidroponik:\n\n" +
			"• Jaga kepekatan nutrisi AB Mix di kisaran 600–900 ppm untuk sayuran daun (Selada, Pakcoy).\n" +
			"• Pertahankan pH air di 5.8–6.5 agar akar menyerap nutrisi maksimal.\n" +
			"• Kuras & bersihkan tandon tiap 2 minggu untuk mencegah lumut dan busuk akar."
	}

	if strings.Contains(q, "pupuk") {
		return "Panduan Singkat Pemupukan:\n\n" +
			"• Tanaman hias daun (Indoor): NPK seimbang atau pupuk daun dosis 1/2 anjuran tiap 3–4 minggu.\n" +
			"• Tanaman berbunga/berbuah (Outdoor): pupuk tinggi Fosfor & Kalium tiap 2 minggu.\n" +
			"• Selalu siram media terlebih dahulu sebelum memberi pupuk cair agar akar tidak terbakar."
	}

	return fmt.Sprintf(
		"Halo! Aku Asisten Kebun RawatKebun. Saat ini kamu memiliki %d tanaman tercatat.\n\n"+
			"Kamu bisa bertanya tentang:\n"+
			"• 'Analisis kondisi kebunku hari ini'\n"+
			"• 'Kenapa daun tanaman menguning atau layu?'\n"+
			"• 'Jadwal pupuk yang tepat untuk indoor dan outdoor'\n"+
			"• 'Tips merawat hidroponik & kadar AB Mix'\n\n"+
			"Atau buka halaman Detail salah satu tanaman lalu ketuk 'Tanya AI' untuk konsultasi spesifik tanaman tersebut!",
		len(plants),
	)
}

func buildSuggestedPrompts(focusPlant *Plant) []string {
	if focusPlant != nil {
		return []string{
			fmt.Sprintf("Bagaimana jadwal siram & cahaya ideal %s?", focusPlant.NamaTanaman),
			fmt.Sprintf("Pupuk apa yang cocok untuk %s?", focusPlant.NamaTanaman),
			fmt.Sprintf("Kenapa daun %s menguning atau layu?", focusPlant.NamaTanaman),
		}
	}
	return []string{
		"Analisis kondisi kebunku hari ini",
		"Kenapa daun tanaman menguning?",
		"Jadwal pupuk yang tepat untuk indoor & outdoor",
		"Tips merawat tanaman hidroponik",
	}
}

func formatDueText(selisih int) string {
	if selisih < 0 {
		return fmt.Sprintf("telat %d hari", -selisih)
	}
	if selisih == 0 {
		return "hari ini"
	}
	return fmt.Sprintf("%d hari lagi", selisih)
}

func safeStr(s *string) string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return "-"
	}
	return strings.TrimSpace(*s)
}
