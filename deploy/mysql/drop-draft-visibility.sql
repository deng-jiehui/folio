-- 仅用于已经有 initial_visibility 的双表版本。未发布的笔记在首次发布时重新选择权限。
USE folio;
ALTER TABLE post_drafts DROP CHECK post_drafts_chk_1, DROP COLUMN initial_visibility;
