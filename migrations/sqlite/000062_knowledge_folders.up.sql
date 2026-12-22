-- Explicitly created document folders. Mirrors
-- migrations/versioned/000148_knowledge_folders.up.sql.
CREATE TABLE knowledge_folders (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    knowledge_base_id VARCHAR(36) NOT NULL,
    folder_path VARCHAR(1024) NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX idx_knowledge_folders_path
    ON knowledge_folders (tenant_id, knowledge_base_id, folder_path);
