CREATE TABLE parking_spots (
  id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  code             VARCHAR(32)  NOT NULL,
  area             VARCHAR(64)  NOT NULL DEFAULT '',
  ref_owner_name   VARCHAR(64)  NOT NULL DEFAULT '',
  owner_user_id    BIGINT UNSIGNED NOT NULL DEFAULT 0,
  ownership_status VARCHAR(16)  NOT NULL DEFAULT 'unclaimed',
  status           VARCHAR(16)  NOT NULL DEFAULT 'active',
  created_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_parking_spots_code (code),
  KEY idx_parking_spots_owner (owner_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE spot_ownership_claims (
  id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  spot_id          BIGINT UNSIGNED NOT NULL,
  user_id          BIGINT UNSIGNED NOT NULL,
  proof            VARCHAR(512) NOT NULL DEFAULT '',
  status           VARCHAR(16)  NOT NULL DEFAULT 'pending',
  reviewer_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  review_note      VARCHAR(255) NOT NULL DEFAULT '',
  reviewed_at      DATETIME     NULL,
  created_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_claims_spot (spot_id),
  KEY idx_claims_user (user_id),
  KEY idx_claims_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE availability_rules (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  spot_id        BIGINT UNSIGNED NOT NULL,
  kind           VARCHAR(16) NOT NULL,
  weekday        INT         NOT NULL DEFAULT 0,
  start_minute   INT         NOT NULL DEFAULT 0,
  end_minute     INT         NOT NULL DEFAULT 0,
  start_at       DATETIME    NULL,
  end_at         DATETIME    NULL,
  deal_mode      VARCHAR(16) NOT NULL,
  unit           VARCHAR(16) NOT NULL,
  price_cents    BIGINT      NOT NULL,
  effective_from DATE        NULL,
  effective_to   DATE        NULL,
  status         VARCHAR(16) NOT NULL DEFAULT 'active',
  created_at     DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_rules_spot (spot_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
