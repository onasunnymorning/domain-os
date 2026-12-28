package postgres

import "gorm.io/gorm"

// countUpTo counts the rows matching returns and stops reading at limit
// rows plus one, which is how it knows there are more. Then, with estimate,
// it asks the planner how many it expects. It runs inside tx, the
// transaction that carries the search's timeout.
//
// Up to limit the count is exact. Past it the answer is the planner's
// figure (estimated), or failing that limit itself (capped).
func countUpTo(tx *gorm.DB, matching func(db *gorm.DB) (*gorm.DB, error), limit int, estimate bool) (count int64, capped, estimated bool, err error) {
	q, err := matching(tx)
	if err != nil {
		return 0, false, false, err
	}
	if err := tx.Table("(?) AS matching", q.Limit(limit+1)).Count(&count).Error; err != nil {
		return 0, false, false, err
	}
	if count <= int64(limit) {
		return count, false, false, nil
	}
	if !estimate {
		return int64(limit), true, false, nil
	}
	// The estimate is a courtesy: without it the answer is the cap. It
	// runs in a transaction of its own (a savepoint here), so that if it
	// fails it is undone alone and the count still stands. It is only
	// believed when it agrees that there are more than the cap.
	var rows int64
	failed := tx.Transaction(func(sp *gorm.DB) error {
		q, err := matching(sp)
		if err != nil {
			return err
		}
		rows, err = plannedRows(sp, q)
		return err
	})
	if failed == nil && rows > int64(limit) {
		return rows, false, true, nil
	}
	return int64(limit), true, false, nil
}

// searchSortLimit is how many rows a text search may match and still have
// its page sorted instead of read in order.
const searchSortLimit = 10_000

// fewMatch says whether at most searchSortLimit rows of table match
// contains, a "contains this text" predicate a trigram index answers, for
// text. It reads the index for at most that many rows, which takes
// milliseconds.
//
// A list ordered by an indexed column and narrowed by such a search has two
// plans: find the matches in the trigram index and sort them, or walk the
// order's index and test each row. The planner chooses by how many rows it
// expects to match, and when it expects many and there are few, the walk
// reads most of the table to fill one page. Asked first, the list can say
// which plan it wants: see orderFor.
func fewMatch(tx *gorm.DB, table, contains, text string) (bool, error) {
	var count int64
	matching := tx.Session(&gorm.Session{NewDB: true}).Table(table).Select("1").Where(contains, text).Limit(searchSortLimit + 1)
	if err := tx.Session(&gorm.Session{NewDB: true}).Table("(?) AS matching", matching).Count(&count).Error; err != nil {
		return false, err
	}
	return count <= searchSortLimit, nil
}

// orderFor is the expression a list orders by column with. When few rows
// match the list's search, it is one no index holds (the column plus zero),
// so the planner cannot walk the order's index and must start from the
// search and sort what it finds. Otherwise it is the column, and the order's
// index is walked: with many matches a page fills quickly.
func orderFor(column string, few bool) string {
	if few {
		return column + " + 0"
	}
	return column
}
