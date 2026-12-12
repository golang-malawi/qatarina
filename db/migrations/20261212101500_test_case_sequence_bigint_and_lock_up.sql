-- +goose Up
ALTER TABLE test_case_sequences
    ALTER COLUMN current_val TYPE BIGINT;

WITH existing_codes AS (
    SELECT
        tc.project_id,
        LOWER(p.code) AS prefix,
        MAX(CASE
            WHEN parsed.suffix ~ '^[0-9]+$'
                 AND LENGTH(LTRIM(parsed.suffix, '0')) BETWEEN 1 AND 19
                 AND (LENGTH(LTRIM(parsed.suffix, '0')) < 19
                      OR LTRIM(parsed.suffix, '0') <= '9223372036854775806')
            THEN LTRIM(parsed.suffix, '0')::BIGINT
        END) AS current_val
    FROM test_cases tc
    JOIN projects p ON p.id = tc.project_id
    CROSS JOIN LATERAL (
        SELECT SUBSTRING(UPPER(tc.code) FROM LENGTH(UPPER(p.code)) + 1) AS suffix
    ) parsed
    WHERE LEFT(UPPER(tc.code), LENGTH(UPPER(p.code))) = UPPER(p.code)
    GROUP BY tc.project_id, LOWER(p.code)
)
INSERT INTO test_case_sequences (project_id, prefix, current_val, last_generated_at)
SELECT project_id, prefix, current_val, now()
FROM existing_codes
WHERE current_val IS NOT NULL
ON CONFLICT (project_id, prefix) DO UPDATE
SET current_val = GREATEST(test_case_sequences.current_val, EXCLUDED.current_val);

-- +goose StatementBegin
CREATE FUNCTION maintain_test_case_code_sequence() RETURNS trigger AS $$
DECLARE
    project_code TEXT;
    suffix TEXT;
BEGIN
    IF NEW.project_id IS NULL THEN
        RETURN NEW;
    END IF;

    IF TG_OP = 'UPDATE'
       AND NEW.project_id IS NOT DISTINCT FROM OLD.project_id
       AND NEW.code IS NOT DISTINCT FROM OLD.code THEN
        RETURN NEW;
    END IF;

    SELECT code INTO project_code
    FROM projects
    WHERE id = NEW.project_id
    FOR UPDATE;

    IF project_code IS NULL
       OR LEFT(UPPER(NEW.code), LENGTH(UPPER(project_code))) <> UPPER(project_code) THEN
        RETURN NEW;
    END IF;

    suffix := LTRIM(SUBSTRING(UPPER(NEW.code) FROM LENGTH(UPPER(project_code)) + 1), '0');
    IF suffix = ''
       OR suffix !~ '^[0-9]+$'
       OR LENGTH(suffix) > 19
       OR (LENGTH(suffix) = 19 AND suffix > '9223372036854775806') THEN
        RETURN NEW;
    END IF;

    INSERT INTO test_case_sequences (project_id, prefix, current_val, last_generated_at)
    VALUES (NEW.project_id, LOWER(project_code), suffix::BIGINT, now())
    ON CONFLICT (project_id, prefix) DO UPDATE
    SET current_val = GREATEST(test_case_sequences.current_val, EXCLUDED.current_val);

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER maintain_test_case_code_sequence
BEFORE INSERT OR UPDATE OF code, project_id ON test_cases
FOR EACH ROW
EXECUTE FUNCTION maintain_test_case_code_sequence();

-- +goose Down
DROP TRIGGER maintain_test_case_code_sequence ON test_cases;
DROP FUNCTION maintain_test_case_code_sequence();
ALTER TABLE test_case_sequences
    ALTER COLUMN current_val TYPE INTEGER;
