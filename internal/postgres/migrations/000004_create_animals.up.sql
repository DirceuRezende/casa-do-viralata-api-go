CREATE EXTENSION IF NOT EXISTS unaccent;

CREATE TABLE animals (
    id             UUID                        NOT NULL PRIMARY KEY,
    slug           VARCHAR(140)                NOT NULL,
    name           VARCHAR(120)                NOT NULL,
    species        VARCHAR(16)                 NOT NULL,
    size           VARCHAR(16)                 NOT NULL,
    age_group      VARCHAR(16)                 NOT NULL,
    age_label      VARCHAR(60)                 NOT NULL,
    sex            VARCHAR(16)                 NOT NULL,
    weight_kg      NUMERIC(5, 2)               NOT NULL,
    neutered       BOOLEAN                     NOT NULL,
    vaccinated     BOOLEAN                     NOT NULL,
    dewormed       BOOLEAN                     NOT NULL,
    good_with_kids BOOLEAN                     NOT NULL,
    good_with_pets BOOLEAN                     NOT NULL,
    short_bio      VARCHAR(400)                NOT NULL,
    story          TEXT                        NOT NULL,
    location       VARCHAR(120)                NOT NULL,
    featured       BOOLEAN                     NOT NULL DEFAULT FALSE,
    status         VARCHAR(16)                 NOT NULL,
    rescued_at     DATE                        NOT NULL,
    created_at     TIMESTAMP(6) WITH TIME ZONE NOT NULL,
    updated_at     TIMESTAMP(6) WITH TIME ZONE NOT NULL,
    CONSTRAINT uk_animals_slug UNIQUE (slug)
);

CREATE INDEX idx_animals_status_featured ON animals (status, featured);
CREATE INDEX idx_animals_filters ON animals (species, size, age_group, sex);

CREATE TABLE animal_temperaments (
    animal_id UUID        NOT NULL,
    position  INT         NOT NULL,
    trait     VARCHAR(80) NOT NULL,
    CONSTRAINT pk_animal_temperaments PRIMARY KEY (animal_id, position),
    CONSTRAINT fk_animal_temperaments_animal FOREIGN KEY (animal_id) REFERENCES animals (id) ON DELETE CASCADE
);

CREATE INDEX idx_animal_temperaments_animal ON animal_temperaments (animal_id);

CREATE TABLE animal_photos (
    id         UUID         NOT NULL PRIMARY KEY,
    animal_id  UUID         NOT NULL,
    object_key VARCHAR(255),
    url        VARCHAR(500) NOT NULL,
    alt        VARCHAR(300) NOT NULL,
    position   INT          NOT NULL,
    CONSTRAINT fk_animal_photos_animal FOREIGN KEY (animal_id) REFERENCES animals (id) ON DELETE CASCADE
);

CREATE INDEX idx_animal_photos_animal_pos ON animal_photos (animal_id, position);
