-- OpenMAX schema для PostgreSQL
-- Все id-поля — BIGINT для единообразия и запаса.

CREATE TABLE users (
    id              BIGINT PRIMARY KEY,
    phone           VARCHAR(20) UNIQUE,
    telegram_id     VARCHAR(64),
    firstname       VARCHAR(59) NOT NULL,
    lastname        VARCHAR(59),
    description     VARCHAR(400),
    avatar_id       VARCHAR(16),
    updatetime      VARCHAR(24),
    lastseen        VARCHAR(24),
    profileoptions  JSONB NOT NULL DEFAULT '{}',
    options         JSONB NOT NULL DEFAULT '{}',
    accountstatus   INTEGER NOT NULL,
    created_at      TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    username        VARCHAR(60) UNIQUE
);

CREATE TABLE tokens (
    phone       VARCHAR(20) NOT NULL,
    token_hash  VARCHAR(64) NOT NULL,
    device_type VARCHAR(256) NOT NULL,
    device_name VARCHAR(256) NOT NULL,
    location    VARCHAR(256) NOT NULL,
    time        BIGINT NOT NULL,
    push_token  VARCHAR(512),
    PRIMARY KEY (phone, token_hash)
);

CREATE TABLE auth_tokens (
    phone      VARCHAR(20) NOT NULL,
    token_hash VARCHAR(64) NOT NULL,
    code_hash  VARCHAR(64) NOT NULL,
    expires    BIGINT NOT NULL,
    state      VARCHAR(16),
    PRIMARY KEY (phone, token_hash)
);

CREATE TABLE user_data (
    phone       VARCHAR(20) NOT NULL UNIQUE PRIMARY KEY,
    user_config JSONB NOT NULL DEFAULT '{}',
    chat_config JSONB NOT NULL DEFAULT '{}'
);

CREATE TABLE chats (
    id    BIGINT PRIMARY KEY,
    owner BIGINT NOT NULL,
    type  VARCHAR(16) NOT NULL
);

CREATE TABLE messages (
    id       BIGINT PRIMARY KEY,
    chat_id  BIGINT NOT NULL,
    sender   BIGINT NOT NULL,
    time     BIGINT NOT NULL,
    text     VARCHAR(4000) NOT NULL,
    attaches JSONB NOT NULL DEFAULT '[]',
    cid      VARCHAR(32) NOT NULL,
    elements JSONB NOT NULL DEFAULT '[]',
    type     VARCHAR(16) NOT NULL
);

CREATE TABLE chat_participants (
    chat_id   BIGINT NOT NULL,
    user_id   BIGINT NOT NULL,
    joined_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (chat_id, user_id)
);

CREATE TABLE contacts (
    owner_id         BIGINT NOT NULL,
    contact_id       BIGINT NOT NULL,
    custom_firstname VARCHAR(64),
    custom_lastname  VARCHAR(64),
    is_blocked       BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (owner_id, contact_id)
);

CREATE TABLE banners (
    id                  VARCHAR(64) PRIMARY KEY,
    title               VARCHAR(256) NOT NULL,
    description         VARCHAR(512) NOT NULL,
    url                 VARCHAR(512) NOT NULL,
    type                INTEGER NOT NULL DEFAULT 1,
    priority            INTEGER NOT NULL DEFAULT 0,
    animoji_id          INTEGER NOT NULL DEFAULT 0,
    repeat              INTEGER NOT NULL DEFAULT 1,
    rerun               BIGINT NOT NULL DEFAULT 0,
    hide_close_button   BOOLEAN NOT NULL DEFAULT FALSE,
    hide_on_click       BOOLEAN NOT NULL DEFAULT FALSE,
    is_title_animated   BOOLEAN NOT NULL DEFAULT FALSE,
    enabled             BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE user_folders (
    id          VARCHAR(64) NOT NULL,
    phone       VARCHAR(20) NOT NULL,
    title       VARCHAR(128) NOT NULL,
    filters     JSONB NOT NULL DEFAULT '[]',
    include     JSONB NOT NULL DEFAULT '[]',
    options     JSONB NOT NULL DEFAULT '[]',
    source_id   INTEGER NOT NULL DEFAULT 1,
    update_time BIGINT NOT NULL DEFAULT 0,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (id, phone)
);

-- Индексы
CREATE INDEX idx_messages_chat_id ON messages (chat_id);
CREATE INDEX idx_messages_chat_time ON messages (chat_id, time DESC);
CREATE INDEX idx_messages_sender ON messages (sender);
CREATE INDEX idx_chat_participants_user_id ON chat_participants (user_id);
CREATE INDEX idx_contacts_owner ON contacts (owner_id);
CREATE UNIQUE INDEX uniq_messages_chat_cid ON messages (chat_id, cid);

-- Передать владение всеми таблицами
--ALTER TABLE users OWNER TO openmax;
--ALTER TABLE tokens OWNER TO openmax;
--ALTER TABLE auth_tokens OWNER TO openmax;
--ALTER TABLE user_data OWNER TO openmax;
--ALTER TABLE chats OWNER TO openmax;
--ALTER TABLE messages OWNER TO openmax;
--ALTER TABLE chat_participants OWNER TO openmax;
--ALTER TABLE contacts OWNER TO openmax;
--ALTER TABLE banners OWNER TO openmax;
--ALTER TABLE user_folders OWNER TO openmax;
