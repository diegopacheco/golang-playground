-- name: CreateBook :one
INSERT INTO books (author_id, title, price_cents, published_year)
VALUES (?, ?, ?, ?)
RETURNING *;

-- name: ListBooksByAuthor :many
SELECT b.*
FROM books b
JOIN authors a ON a.id = b.author_id
WHERE a.name = ?
ORDER BY b.published_year, b.title;

-- name: CountBooks :one
SELECT COUNT(*) FROM books;
