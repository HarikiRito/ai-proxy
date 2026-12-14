-- Disable the enforcement of foreign-keys constraints
PRAGMA foreign_keys = off;
-- Create "new_virtualmodels_tiers" table
CREATE TABLE `new_virtualmodels_tiers` (`id` uuid NOT NULL, `priority` integer NOT NULL, `enabled` bool NOT NULL DEFAULT (true), `virtual_model_tiers` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `virtualmodels_tiers_virtualmodels_models_tiers` FOREIGN KEY (`virtual_model_tiers`) REFERENCES `virtualmodels_models` (`id`) ON DELETE CASCADE);
-- Copy rows from old table "virtualmodels_tiers" to new temporary table "new_virtualmodels_tiers"
INSERT INTO `new_virtualmodels_tiers` (`id`, `priority`, `virtual_model_tiers`) SELECT `id`, `priority`, `virtual_model_tiers` FROM `virtualmodels_tiers`;
-- Drop "virtualmodels_tiers" table after copying rows
DROP TABLE `virtualmodels_tiers`;
-- Rename temporary table "new_virtualmodels_tiers" to "virtualmodels_tiers"
ALTER TABLE `new_virtualmodels_tiers` RENAME TO `virtualmodels_tiers`;
-- Create index "virtualmodeltier_priority_virtual_model_tiers" to table: "virtualmodels_tiers"
CREATE UNIQUE INDEX `virtualmodeltier_priority_virtual_model_tiers` ON `virtualmodels_tiers` (`priority`, `virtual_model_tiers`);
-- Enable back the enforcement of foreign-keys constraints
PRAGMA foreign_keys = on;
