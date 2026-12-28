-- The entry for the client itself. Later hubs create it with the first admin account.
INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at)
SELECT '@miese-client', 'miese.gg', '', '[]', id, created_at FROM users WHERE role = 'admin' ORDER BY created_at, id LIMIT 1;
