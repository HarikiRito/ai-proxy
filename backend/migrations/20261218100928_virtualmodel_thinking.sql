-- Add column "thinking" to table: "virtualmodels_models"
ALTER TABLE `virtualmodels_models` ADD COLUMN `thinking` text NOT NULL DEFAULT ('');
