package seeds

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/export"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
	"github.com/roysitumorang/lestari-backend/sanitizers"
)

// ProductsInfo counts what Products did.
type ProductsInfo struct {
	StoreName string
	// Skipped counts the rows whose name the store already has.
	Categories, Products, Skipped int
}

// Products adds the products of an .xlsx or .csv file to the main branch of the owner with this email. The columns are
// those of the import template, and "category": the name of a category, which is created when the store doesn't have it.
// Every product gets the next free barcode of the shop, also when the file has one; without a SKU it gets the next free one.
//
// It saves everything or nothing. A name that the store already has is skipped, so running it again adds nothing.
func Products(ctx context.Context, a Deps, email, filename string) (*ProductsInfo, error) {
	rows, err := readRows(filename)
	if err != nil {
		return nil, err
	}
	owner, err := findOwner(ctx, a, email)
	if err != nil {
		return nil, err
	}
	ctx = models.WithAuditor(ctx, &models.Auditor{UserID: owner.ID, StoreID: owner.StoreID})
	tx, err := repositories.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	categoryIDs, err := idsByName(ctx, tx, `SELECT LOWER(t.name), t.id FROM categories t WHERE t.store_id = $1 AND t.deleted_at IS NULL`, owner.StoreID)
	if err != nil {
		return nil, err
	}
	productIDs, err := idsByName(ctx, tx, `SELECT LOWER(t.name), t.id FROM products t WHERE t.store_id = $1 AND t.parent_id IS NULL AND t.deleted_at IS NULL`, owner.StoreID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	response := &ProductsInfo{StoreName: owner.StoreName}
	inFile := map[string]int{}
	for i, row := range rows {
		rowNo := i + 2 // the header is row 1
		name, _ := row["name"].(string)
		name = helper.NormalizeProductName(name)
		key := strings.ToLower(name)
		if first, ok := inFile[key]; ok {
			return nil, fmt.Errorf("row %d: %q is also in row %d", rowNo, name, first)
		}
		inFile[key] = rowNo
		if _, ok := productIDs[key]; ok {
			response.Skipped++
			continue
		}
		delete(row, "barcode") // the shop uses barcodes of its own
		if category, _ := row["category"].(string); category != "" {
			id, ok := categoryIDs[strings.ToLower(category)]
			if !ok {
				created, err := a.CategoryService.CreateCategory(ctx, tx, &models.Category{StoreID: owner.StoreID, Name: category, CreatedAt: now, UpdatedAt: now})
				if err != nil {
					return nil, fmt.Errorf("row %d: category %q: %w", rowNo, category, err)
				}
				id = created.ID
				categoryIDs[strings.ToLower(category)] = id
				response.Categories++
			}
			row["category_id"] = id.String()
		}
		request, err := sanitizers.ValidateProductRow(row, true)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", rowNo, err)
		}
		if _, err = a.ProductService.CreateProduct(ctx, tx, request.Apply(&models.Product{
			StoreID: owner.StoreID, BranchID: owner.BranchID, CreatedAt: now, UpdatedAt: now,
		})); err != nil {
			return nil, fmt.Errorf("row %d: %q: %w", rowNo, name, err)
		}
		response.Products++
	}
	return response, tx.Commit(ctx)
}

func readRows(filename string) ([]map[string]any, error) {
	f, err := os.Open(filename) //nolint:gosec // the operator names the file
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head, records, err := export.ReadTable(filepath.Base(filename), f)
	if err != nil {
		return nil, err
	}
	return sanitizers.TableRows(head, records), nil
}

type owner struct {
	ID, StoreID, BranchID uuid.UUID
	StoreName             string
}

func findOwner(ctx context.Context, a Deps, email string) (*owner, error) {
	response := &owner{}
	err := a.DB.QueryRow(ctx, `SELECT u.id, s.id, s.name, b.id
	FROM users u
	JOIN stores s ON s.id = u.store_id
	JOIN branches b ON b.store_id = s.id AND b.is_head_office
	WHERE LOWER(u.email) = LOWER($1)
		AND u.role = $2
		AND u.deleted_at IS NULL`, strings.TrimSpace(email), models.RoleOwner).Scan(&response.ID, &response.StoreID, &response.StoreName, &response.BranchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("no owner signs in with %q", email)
	}
	return response, err
}

func idsByName(ctx context.Context, tx pgx.Tx, query string, storeID uuid.UUID) (map[string]uuid.UUID, error) {
	rows, err := tx.Query(ctx, query, storeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	response := map[string]uuid.UUID{}
	for rows.Next() {
		var name string
		var id uuid.UUID
		if err = rows.Scan(&name, &id); err != nil {
			return nil, err
		}
		response[name] = id
	}
	return response, rows.Err()
}
