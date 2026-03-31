CREATE TYPE privacy_deletion_status AS ENUM ('pending', 'accepted', 'executed', 'executed_with_error');

CREATE TABLE privacy_deletion (
  id           uuid                    PRIMARY KEY,
  confirmed_by uuid                    NOT NULL,
  confirmed_on uuid                    NOT NULL,
  user_id      uuid                    NOT NULL,
  student_id   uuid                    REFERENCES student(id),
  status       privacy_deletion_status NOT NULL DEFAULT 'pending',
  date_created timestamptz             NOT NULL DEFAULT now(),
  valid_until  timestamptz             NOT NULL
);

CREATE TABLE privacy_deletion_service (
  id                  uuid                    PRIMARY KEY,
  deletion_request_id uuid                    REFERENCES privacy_deletion(id),
  service_name        text                    NOT NULL,
  status              privacy_deletion_status NOT NULL DEFAULT 'pending',
  error_msg           text,
);
