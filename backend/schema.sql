CREATE DATABASE IF NOT EXISTS eservice CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE eservice;

CREATE TABLE IF NOT EXISTS uploads (
    upload_id VARCHAR(100) PRIMARY KEY,
    filename VARCHAR(255) NOT NULL,
    total_chunks INT NOT NULL,
    status ENUM('uploading', 'completed') NOT NULL DEFAULT 'uploading',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS uploaded_chunks (
    upload_id VARCHAR(100) NOT NULL,
    chunk_index INT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (upload_id, chunk_index),
    CONSTRAINT fk_uploaded_chunks_upload
        FOREIGN KEY (upload_id) REFERENCES uploads(upload_id)
        ON DELETE CASCADE
);
