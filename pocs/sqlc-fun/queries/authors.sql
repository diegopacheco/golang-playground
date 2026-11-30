-- name: CreateAuthor :one
INSERT INTO authors (name) VALUES (?) RETURNING *;

-- name: GetAuthorByName :one
SELECT * FROM authors WHERE name = ?;

-- name: ListAuthors :many
SELECT * FROM authors ORDER BY name;

-- name: DeleteAuthor :execrows
DELETE FROM authors WHERE name = ?;

-- name: AuthorStats :many
SELECT a.name,
       COUNT(b.id) AS books,
       CAST(COALESCE(SUM(b.price_cents), 0) AS INTEGER) AS total_cents
FROM authors a
LEFT JOIN books b ON b.author_id = a.id
GROUP BY a.id, a.name
ORDER BY a.name;
