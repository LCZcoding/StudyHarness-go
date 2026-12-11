-- 账号自带的 DeepSeek Key 由应用使用服务端密钥加密。
-- 密文字段包含 AES-GCM 的随机 nonce，原始 Key 不写入数据库。
CREATE TABLE IF NOT EXISTS t_user_deepseek_key (
    user_id    UUID        PRIMARY KEY REFERENCES t_user(id) ON DELETE CASCADE,
    ciphertext BYTEA      NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
