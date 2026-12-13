-- Create "pins_pins" table
CREATE TABLE `pins_pins` (`id` uuid NOT NULL, `key` text NOT NULL, `last_used_at` datetime NOT NULL, `entry_id` uuid NOT NULL, `provider_key_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `pins_pins_virtualmodels_entries_entry` FOREIGN KEY (`entry_id`) REFERENCES `virtualmodels_entries` (`id`) ON DELETE CASCADE, CONSTRAINT `pins_pins_providers_keys_provider_key` FOREIGN KEY (`provider_key_id`) REFERENCES `providers_keys` (`id`) ON DELETE CASCADE);
-- Create index "pins_pins_key_key" to table: "pins_pins"
CREATE UNIQUE INDEX `pins_pins_key_key` ON `pins_pins` (`key`);
