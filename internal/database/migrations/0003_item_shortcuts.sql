ALTER TABLE clipboard_items ADD COLUMN shortcut TEXT;

CREATE UNIQUE INDEX idx_clipboard_items_shortcut ON clipboard_items (shortcut)
    WHERE shortcut IS NOT NULL AND shortcut <> '';