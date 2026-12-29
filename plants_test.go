package main

import (
	"testing"
	"time"
)

func initTestTZ(t *testing.T) {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("failed to load Asia/Jakarta: %v", err)
	}
	time.Local = loc
}

func TestValidatePlantRequest_ValidAndDefaults(t *testing.T) {
	initTestTZ(t)
	today := todayWIB().Format("2006-01-02")
	interval := 3

	req := PlantRequest{
		NamaTanaman:       "Monstera Deliciosa",
		JenisTanaman:      "Indoor",
		TanggalTanam:      today,
		IntervalSiramHari: &interval,
		KondisiTanaman:    "Sehat",
	}

	out, errs := validatePlantRequest(req, true)
	if len(errs) != 0 {
		t.Fatalf("expected no validation errors, got %+v", errs)
	}
	if out.FotoURL == nil || *out.FotoURL != "preset:indoor" {
		t.Fatalf("expected default preset:indoor photo, got %v", out.FotoURL)
	}
	if out.TerakhirDisiram.Format("2006-01-02") != today {
		t.Fatalf("expected default terakhir_disiram today (%s), got %s", today, out.TerakhirDisiram.Format("2006-01-02"))
	}
}

func TestValidatePlantRequest_RejectsBadDatesAndInterval(t *testing.T) {
	initTestTZ(t)
	today := todayWIB()
	yesterday := today.AddDate(0, 0, -1).Format("2006-01-02")
	todayStr := today.Format("2006-01-02")
	badInterval := 0

	req := PlantRequest{
		NamaTanaman:       "A",
		JenisTanaman:      "Bonsai",
		TanggalTanam:      todayStr,
		IntervalSiramHari: &badInterval,
		TerakhirDisiram:   yesterday,
		KondisiTanaman:    "Bagus",
	}

	_, errs := validatePlantRequest(req, false)
	for _, key := range []string{"nama_tanaman", "jenis_tanaman", "interval_siram_hari", "terakhir_disiram", "kondisi_tanaman"} {
		if _, ok := errs[key]; !ok {
			t.Errorf("expected validation error for %s, got %+v", key, errs)
		}
	}
}

func TestBuildCareRecommendation_BySpeciesAndCondition(t *testing.T) {
	initTestTZ(t)
	today := todayWIB()

	p := Plant{
		ID:                1,
		NamaTanaman:       "Monstera Deliciosa",
		JenisTanaman:      "Indoor",
		TanggalTanam:      today.AddDate(0, -1, 0),
		IntervalSiramHari: 4,
		TerakhirDisiram:   today.AddDate(0, 0, -5),
		KondisiTanaman:    "Perlu Pupuk",
	}

	resp := toPlantResponse(p)
	if resp.SelisihHari != -1 {
		t.Fatalf("expected selisih_hari -1, got %d", resp.SelisihHari)
	}
	if resp.RekomendasiPerawatan.IntervalSaranHari != 4 {
		t.Fatalf("expected interval_saran_hari 4, got %d", resp.RekomendasiPerawatan.IntervalSaranHari)
	}
	if len(resp.RekomendasiPerawatan.Checklist) < 4 {
		t.Fatalf("expected checklist with priority watering + care items, got %v", resp.RekomendasiPerawatan.Checklist)
	}
}

func TestSmartFallbackReply_GardenSummary(t *testing.T) {
	initTestTZ(t)
	today := todayWIB()
	plants := []Plant{
		{
			ID:                1,
			NamaTanaman:       "Selada Keriting",
			JenisTanaman:      "Hidroponik",
			TanggalTanam:      today.AddDate(0, 0, -10),
			IntervalSiramHari: 2,
			TerakhirDisiram:   today.AddDate(0, 0, -3),
			KondisiTanaman:    "Perlu Pupuk",
		},
	}

	reply := buildSmartFallbackReply("Analisis kondisi kebunku hari ini", plants, nil)
	if reply == "" {
		t.Fatal("expected non-empty AI fallback reply")
	}
}

func TestPlantCatalogAndDefaultPhoto(t *testing.T) {
	catalog := getPlantCatalog()
	if len(catalog) < 6 {
		t.Fatalf("expected at least 6 catalog presets, got %d", len(catalog))
	}
	if defaultPhotoForJenis("Outdoor") != "preset:outdoor" {
		t.Errorf("unexpected default photo for Outdoor")
	}
	if defaultPhotoForJenis("Hidroponik") != "preset:hidroponik" {
		t.Errorf("unexpected default photo for Hidroponik")
	}
	if defaultPhotoForJenis("Indoor") != "preset:indoor" {
		t.Errorf("unexpected default photo for Indoor")
	}
}

func TestValidatePlantRequest_PhotoURLValidation(t *testing.T) {
	initTestTZ(t)
	today := todayWIB().Format("2006-01-02")
	interval := 3
	badPhoto := "ftp://invalid.example.com/plant.png"

	req := PlantRequest{
		NamaTanaman:       "Lidah Mertua",
		JenisTanaman:      "Indoor",
		TanggalTanam:      today,
		IntervalSiramHari: &interval,
		KondisiTanaman:    "Sehat",
		FotoURL:           &badPhoto,
	}

	_, errs := validatePlantRequest(req, true)
	if _, ok := errs["foto_url"]; !ok {
		t.Fatalf("expected foto_url validation error for invalid scheme, got %+v", errs)
	}
}

func TestFormatDueText(t *testing.T) {
	if got := formatDueText(-2); got != "telat 2 hari" {
		t.Errorf("expected 'telat 2 hari', got %q", got)
	}
	if got := formatDueText(0); got != "hari ini" {
		t.Errorf("expected 'hari ini', got %q", got)
	}
	if got := formatDueText(3); got != "3 hari lagi" {
		t.Errorf("expected '3 hari lagi', got %q", got)
	}
}
