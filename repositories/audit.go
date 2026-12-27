package repositories

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"
	"uuid"

	"github.com/goccy/go-json"
	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/i18n"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/pools"
)

// What was done to a record, in the action of an activity: "categories_updated".
const (
	auditCreated = "created"
	auditUpdated = "updated"
	auditDeleted = "deleted"
)

// auditSource tells how the rows of a table appear in the activity log.
type auditSource struct {
	// entity is the table the log names; empty: the table itself
	entity string
	// item is what people call it
	item string
	// label is the attribute that names a row; empty: name
	label string
	// document selects key, id and document of rows t with ANY($1); empty: the row as it is stored
	document string
}

var auditSources = map[string]auditSource{
	"branches":        {item: "Branch"},
	"cash_drawers":    {item: "Cash drawer"},
	"categories":      {item: "Category"},
	"discounts":       {item: "Discount"},
	"fees":            {item: "Fee"},
	"payment_methods": {item: "Payment method"},
	"products": {item: "Product", document: `SELECT t.id AS key
		, t.id
		, TO_JSONB(t) || JSONB_BUILD_OBJECT('name', CONCAT_WS(' / ', t.name, t.variant_name)) AS document
	FROM products t
	WHERE t.id = ANY($1)
	ORDER BY t.id`},
	"returns":         {item: "Sales return", label: "return_number"},
	"sales":           {item: "Sale", label: "receipt_number"},
	"settings":        {item: "Settings"},
	"shifts":          {item: "Shift", label: "cash_drawer"},
	"stock_opnames":   {item: "Stock opname", label: "code"},
	"stock_transfers": {item: "Stock transfer", label: "transfer_number"},
	"stores":          {item: "Store"},
	"taxes":           {item: "Tax"},
	"users":           {item: "User"},
	"finance_entries": {item: "Cash entry", label: "category", document: `SELECT t.id AS key
		, t.id
		, TO_JSONB(t) - 'cash_drawer_id' || JSONB_BUILD_OBJECT('cash_drawer', (SELECT r.name FROM cash_drawers r WHERE r.id = t.cash_drawer_id)) AS document
	FROM finance_entries t
	WHERE t.id = ANY($1)
	ORDER BY t.id`},
	// a product as a branch sells it: its shared attributes with the prices and the stock of the branch
	"branch_products": {entity: "products", item: "Product", document: `SELECT t.id AS key
		, p.id
		, TO_JSONB(t) || TO_JSONB(p) - 'category_id' - 'tax_id' || JSONB_BUILD_OBJECT(
			'category', (SELECT r.name FROM categories r WHERE r.id = p.category_id)
			, 'tax', (SELECT r.name FROM taxes r WHERE r.id = p.tax_id)
			, 'name', CONCAT_WS(' / ', p.name, p.variant_name)
		) AS document
	FROM branch_products t
	JOIN products p ON p.id = t.product_id
	WHERE t.id = ANY($1)
	ORDER BY t.id`},
}

func init() {
	source := auditSources["shifts"]
	source.document = `SELECT t.id AS key
		, t.id
		, TO_JSONB(t) - 'cash_drawer_id' || JSONB_BUILD_OBJECT('cash_drawer', (SELECT r.name FROM cash_drawers r WHERE r.id = t.cash_drawer_id)) AS document
	FROM shifts t
	WHERE t.id = ANY($1)
	ORDER BY t.id`
	auditSources["shifts"] = source
}

// auditIgnored are the attributes that every write sets, that identify a row, or that must never be shown.
var auditIgnored = map[string]struct{}{
	"id": {}, "store_id": {}, "branch_id": {}, "product_id": {}, "parent_id": {}, "shift_id": {}, "sale_id": {},
	"created_by": {}, "created_at": {}, "updated_by": {}, "updated_at": {}, "deleted_by": {}, "deleted_at": {}, "deletion_reason": {},
	"password_hash": {}, "two_factor_secret": {}, "two_factor_pending": {}, "recovery_codes": {}, "last_login_at": {},
}

// auditMasked are logged as changed, without their values.
var auditMasked = map[string]string{"password_hash": "password"}

const auditMask = "••••••"

// auditRow is a row as the log compares it.
type auditRow struct {
	Key      uuid.UUID
	ID       uuid.UUID
	Document map[string]any
}

// by is who writes in ctx, for created_by, updated_by and deleted_by.
func by(ctx context.Context) uuid.UUID {
	return models.AuditorOf(ctx).UserID
}

// readAudit reads rows for the log. Locked, they stay as they are until the transaction ends.
func readAudit(ctx context.Context, tx pgx.Tx, ctxt, table string, lock bool, keys []uuid.UUID) ([]*auditRow, error) {
	source := auditSources[table]
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	sb.Reset()
	if source.document != "" {
		_, _ = sb.WriteString(source.document)
	} else {
		_, _ = fmt.Fprintf(sb, "SELECT t.id AS key, t.id, TO_JSONB(t) AS document FROM %s t WHERE t.id = ANY($1) ORDER BY t.id", table)
	}
	if lock {
		_, _ = sb.WriteString(" FOR NO KEY UPDATE OF t")
	}
	return queryRows[auditRow](ctx, tx, ctxt, sb.String(), keys)
}

// audit locks rows of a table, runs write, and logs what write changed in the same transaction: both are saved, or
// neither. When write changed nothing that people see, nothing is logged.
func audit(ctx context.Context, tx pgx.Tx, ctxt, action, table, reason string, at time.Time, write func() error, keys ...uuid.UUID) error {
	before, err := readAudit(ctx, tx, ctxt, table, true, keys)
	if err != nil {
		return err
	}
	if err = write(); err != nil {
		return err
	}
	after := map[uuid.UUID]*auditRow{}
	if action != auditDeleted {
		rows, err := readAudit(ctx, tx, ctxt, table, false, keys)
		if err != nil {
			return err
		}
		for _, row := range rows {
			after[row.Key] = row
		}
	}
	for _, row := range before {
		changed := changedAttributes(row.Document, nil)
		if action != auditDeleted {
			current, ok := after[row.Key]
			if !ok {
				continue
			}
			if changed = changedAttributes(row.Document, current.Document); len(changed) == 0 {
				continue
			}
		}
		if err = logChange(ctx, tx, ctxt, action, table, reason, at, row, changed); err != nil {
			return err
		}
	}
	return nil
}

// auditNew logs rows that were just created.
func auditNew(ctx context.Context, tx pgx.Tx, ctxt, table string, at time.Time, keys ...uuid.UUID) error {
	rows, err := readAudit(ctx, tx, ctxt, table, false, keys)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err = logChange(ctx, tx, ctxt, auditCreated, table, "", at, row, changedAttributes(nil, row.Document)); err != nil {
			return err
		}
	}
	return nil
}

// changedAttributes compares two versions of a row: {attribute: [old, new]}.
func changedAttributes(before, after map[string]any) map[string][2]any {
	response := map[string][2]any{}
	for attribute, name := range auditMasked {
		if old, current := before[attribute], after[attribute]; old != nil && current != nil && old != current {
			response[name] = [2]any{auditMask, auditMask}
		}
	}
	for attribute, old := range before {
		if _, ok := auditIgnored[attribute]; !ok && !reflect.DeepEqual(old, after[attribute]) {
			response[attribute] = [2]any{old, after[attribute]}
		}
	}
	for attribute, current := range after {
		if _, ok := auditIgnored[attribute]; ok || current == nil {
			continue
		}
		if _, ok := before[attribute]; !ok {
			response[attribute] = [2]any{nil, current}
		}
	}
	return response
}

var auditDescriptions = map[string]i18n.Text{
	auditCreated: i18n.Tr("Added {item}: {name}"),
	auditUpdated: i18n.Tr("Changed {item}: {name}"),
	auditDeleted: i18n.Tr("Deleted {item}: {name}"),
}

func logChange(ctx context.Context, tx pgx.Tx, ctxt, action, table, reason string, at time.Time, row *auditRow, changed map[string][2]any) error {
	source, auditor := auditSources[table], models.AuditorOf(ctx)
	entity, label := source.entity, source.label
	if entity == "" {
		entity = table
	}
	if label == "" {
		label = "name"
	}
	name, _ := row.Document[label].(string)
	document, err := json.Marshal(changed)
	if err != nil {
		return err
	}
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	sb.Reset()
	_, _ = sb.WriteString(insertActivity)
	_, err = execute(ctx, tx, ctxt, sb.String(), auditor.StoreID, entity+"_"+action, entity, row.ID, document, reason, auditDescriptions[action].Key,
		i18n.Params("item", i18n.Tr(source.item), "name", name), auditor.IPAddress, auditor.UserAgent, auditor.UserID, at)
	return err
}

// auditProducts is audit for products of a branch, with their prices, stock and shared attributes.
func auditProducts(ctx context.Context, tx pgx.Tx, ctxt string, branchID uuid.UUID, at time.Time, write func() error, productIDs ...uuid.UUID) error {
	keys, err := queryValue[[]uuid.UUID](ctx, tx, ctxt, "SELECT COALESCE(ARRAY_AGG(t.id ORDER BY t.id), '{}') FROM branch_products t WHERE t.branch_id = $1 AND t.product_id = ANY($2)", branchID, productIDs)
	if err != nil {
		return err
	}
	return audit(ctx, tx, ctxt, auditUpdated, "branch_products", "", at, write, keys...)
}

// deleteRows marks the rows of a filter as deleted and logs it. condition is the WHERE clause of rows t that are not
// deleted yet; it returns how many there were.
func deleteRows(ctx context.Context, tx pgx.Tx, ctxt, table, condition string, params []any, deletion *models.Deletion) (int64, error) {
	if strings.TrimSpace(condition) == "" {
		return 0, fmt.Errorf("%s: refusing to delete without a condition", table)
	}
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	sb.Reset()
	_, _ = fmt.Fprintf(sb, "SELECT COALESCE(ARRAY_AGG(x.id), '{}') FROM (SELECT t.id FROM %s t %s ORDER BY t.id FOR UPDATE OF t) x", table, condition)
	ids, err := queryValue[[]uuid.UUID](ctx, tx, ctxt, sb.String(), params...)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	err = audit(ctx, tx, ctxt, auditDeleted, table, deletion.Reason, deletion.At, func() error {
		sb.Reset()
		_, _ = fmt.Fprintf(sb, `UPDATE %s SET
			deleted_by = $2
			, deleted_at = $3
			, deletion_reason = $4
		WHERE id = ANY($1)`, table)
		_, err := execute(ctx, tx, ctxt, sb.String(), ids, by(ctx), deletion.At, deletion.Reason)
		return err
	}, ids...)
	return int64(len(ids)), err
}
