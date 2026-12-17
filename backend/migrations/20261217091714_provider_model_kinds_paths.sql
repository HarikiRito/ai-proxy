-- Add column "paths" to table: "providers_providers"
ALTER TABLE `providers_providers` ADD COLUMN `paths` json NULL;
-- Backfill "models" from a list of ids to a list of {id, kind} objects; existing models are chat. Skips rows already converted.
UPDATE `providers_providers` SET `models` = (
  SELECT json_group_array(json_object('id', `value`, 'kind', 'chat')) FROM json_each(`providers_providers`.`models`)
) WHERE json_valid(`models`) AND json_type(`models`) = 'array' AND json_array_length(`models`) > 0 AND json_type(`models`, '$[0]') = 'text';
