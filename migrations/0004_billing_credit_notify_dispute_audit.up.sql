CREATE TABLE billing_records (
  id                      BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  booking_id              BIGINT UNSIGNED NOT NULL,
  renter_user_id          BIGINT UNSIGNED NOT NULL,
  owner_user_id           BIGINT UNSIGNED NOT NULL,
  renter_payable_cents    BIGINT NOT NULL DEFAULT 0,
  owner_receivable_cents  BIGINT NOT NULL DEFAULT 0,
  platform_retained_cents BIGINT NOT NULL DEFAULT 0,
  amount_cents            BIGINT NOT NULL DEFAULT 0,
  period                  VARCHAR(7) NOT NULL,
  created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_billing_period (period),
  KEY idx_billing_owner (owner_user_id, period),
  KEY idx_billing_renter (renter_user_id, period),
  KEY idx_billing_booking (booking_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE credit_events (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id       BIGINT UNSIGNED NOT NULL,
  type          VARCHAR(32) NOT NULL,
  delta         INT         NOT NULL,
  booking_id    BIGINT UNSIGNED NOT NULL DEFAULT 0,
  actor_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  note          VARCHAR(255) NOT NULL DEFAULT '',
  created_at    DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_credit_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE notifications (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id      BIGINT UNSIGNED NOT NULL,
  channel      VARCHAR(16)  NOT NULL DEFAULT 'wechat_template',
  template     VARCHAR(64)  NOT NULL,
  content      TEXT         NOT NULL,
  status       VARCHAR(16)  NOT NULL DEFAULT 'sent',
  related_type VARCHAR(32)  NOT NULL DEFAULT '',
  related_id   BIGINT UNSIGNED NOT NULL DEFAULT 0,
  created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_notifications_user (user_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE disputes (
  id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  initiator_user_id BIGINT UNSIGNED NOT NULL,
  booking_id        BIGINT UNSIGNED NOT NULL,
  description       VARCHAR(1024) NOT NULL DEFAULT '',
  status            VARCHAR(16)   NOT NULL DEFAULT 'open',
  handler_user_id   BIGINT UNSIGNED NOT NULL DEFAULT 0,
  resolution        VARCHAR(1024) NOT NULL DEFAULT '',
  created_at        DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
  resolved_at       DATETIME      NULL,
  PRIMARY KEY (id),
  KEY idx_disputes_status (status),
  KEY idx_disputes_booking (booking_id),
  KEY idx_disputes_initiator (initiator_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE audit_logs (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  actor_user_id BIGINT UNSIGNED NOT NULL,
  action        VARCHAR(64) NOT NULL,
  target_type   VARCHAR(32) NOT NULL,
  target_id     BIGINT UNSIGNED NOT NULL,
  detail        VARCHAR(1024) NOT NULL DEFAULT '',
  created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_audit_actor (actor_user_id, id),
  KEY idx_audit_action (action, id),
  KEY idx_audit_target (target_type, target_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
