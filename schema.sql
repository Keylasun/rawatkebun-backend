CREATE DATABASE IF NOT EXISTS rawatkebun
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

USE rawatkebun;

CREATE TABLE IF NOT EXISTS users (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  username VARCHAR(50) NOT NULL UNIQUE,
  email VARCHAR(100) NOT NULL UNIQUE,
  password_hash VARCHAR(255) NOT NULL,
  full_name VARCHAR(100) NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS plants (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  user_id BIGINT NOT NULL,
  nama_tanaman VARCHAR(100) NOT NULL,
  jenis_tanaman ENUM('Indoor', 'Outdoor', 'Hidroponik') NOT NULL,
  tanggal_tanam DATE NOT NULL,
  interval_siram_hari INT NOT NULL,
  terakhir_disiram DATE NOT NULL,
  kondisi_tanaman ENUM('Sehat', 'Perlu Pupuk', 'Sakit') NOT NULL,
  catatan_perawatan TEXT NULL,
  foto_url MEDIUMTEXT NULL,
  google_calendar_event_id VARCHAR(255) NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  CONSTRAINT fk_plants_user
    FOREIGN KEY (user_id) REFERENCES users(id)
    ON DELETE CASCADE,
  CONSTRAINT chk_interval_siram
    CHECK (interval_siram_hari >= 1 AND interval_siram_hari <= 365)
);
