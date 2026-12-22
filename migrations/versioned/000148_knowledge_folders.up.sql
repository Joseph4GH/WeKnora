-- Explicitly created document folders. Folders inferred from
-- knowledges.folder_path still supply their own nodes; these rows let an empty
-- folder the user created exist on its own until documents are filed into it.
CREATE TABLE knowledge_folders (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    knowledge_base_id VARCHAR(36) NOT NULL,
    folder_path VARCHAR(1024) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX idx_knowledge_folders_path
    ON knowledge_folders (tenant_id, knowledge_base_id, folder_path);
