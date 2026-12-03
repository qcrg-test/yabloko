-- +goose Up
CREATE TABLE organizations (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE CHECK (length(trim(name)) > 0)
);
ALTER TABLE users ADD COLUMN organization_id INTEGER REFERENCES organizations(id);

INSERT INTO organizations(name)
SELECT DISTINCT trim(organization) FROM users WHERE role='organizer' AND trim(organization)<>'';
UPDATE users
SET organization_id=(SELECT id FROM organizations WHERE name=trim(users.organization))
WHERE role='organizer' AND trim(organization)<>'';

-- +goose Down
ALTER TABLE users DROP COLUMN organization_id;
DROP TABLE organizations;
