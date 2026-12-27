package sql

import (
	. "github.com/onsi/gomega"
	"github.com/uaraven/csql/core"
	"testing"
)

func TestSelectWithoutFrom(t *testing.T) {
	g := NewGomegaWithT(t)
	query := ParseSQL("SELECT 54334/12")
	g.Expect(query.Select.String()).To(Equal("SELECT 54334 / 12"))
	rows := Transform(&query).GetRows()
	g.Expect(rows).To(HaveLen(1))
	g.Expect(rows[0].Values()).To(Equal([]core.Value{core.NewIntValue(4527)}))

	rows = ExecuteSql("SELECT 2 + 3 AS total, 'hello' AS greeting").GetRows()
	g.Expect(core.RowsToSlice(rows, "total", "greeting")).To(Equal([][]interface{}{
		{int64(5), "hello"},
	}))
}

func TestSelectWithoutFromWhere(t *testing.T) {
	g := NewGomegaWithT(t)
	g.Expect(ExecuteSql("SELECT 1 WHERE 1 = 2").GetRows()).To(BeEmpty())
	g.Expect(ExecuteSql("SELECT 1 WHERE 1 = 1").GetRows()).To(HaveLen(1))
}

func TestSelectWithoutFromCountAndUnion(t *testing.T) {
	g := NewGomegaWithT(t)
	rows := ExecuteSql("SELECT COUNT(*) AS n UNION SELECT 2 AS n;").GetRows()
	g.Expect(core.RowsToSlice(rows, "n")).To(Equal([][]interface{}{{int64(1)}, {int64(2)}}))
}

func TestSelectWithoutFromStatementEnd(t *testing.T) {
	g := NewGomegaWithT(t)
	query := ParseSQL("SELECT 1 AS n INTO TEMP numbers; -- done")
	g.Expect(query.Into.TempTable).To(BeTrue())
	g.Expect(query.Into.Destination).To(Equal(Identifier("numbers")))

	for _, invalid := range []string{"SELECT 1 2", "SELECT 1 FORM users", "SELECT 1 AS first extra", "SELECT 1; SELECT 2"} {
		g.Expect(func() { ParseSQL(invalid) }).To(Panic(), invalid)
	}
}

func TestSelectWithoutFromColumn(t *testing.T) {
	g := NewGomegaWithT(t)
	for _, column := range []string{"*", "t.*", "missing", "__row_id"} {
		g.Expect(func() { ExecuteSql("SELECT " + column) }).
			To(PanicWith(MatchError("Cannot select " + column + " without a FROM clause")))
	}
}

func TestOrderByCalculatedColumn(t *testing.T) {
	g := NewGomegaWithT(t)
	rows := ExecuteSql(` select city || ',' || country as city, population/10000 as bucket from "../test-data/cities" order by 2 desc,1`).
		GetRows()

	columns := []string{"city", "bucket"}
	g.Expect(core.RowsToSlice(rows, columns...)).To(ContainElements(
		[]interface{}{"London,UK", int64(879)},
		[]interface{}{"Warsaw,Poland", int64(305)},
		[]interface{}{"Odesa,Ukraine", int64(101)},
		[]interface{}{"London,Canada", int64(42)},
		[]interface{}{"Waterloo,Canada", int64(12)},
		[]interface{}{"Dubrovnik,Croatia", int64(4)},
		[]interface{}{"Waterloo,Belgium", int64(3)},
		[]interface{}{"London,USA", int64(1)},
		[]interface{}{"Odessa,Canada", int64(1)},
		[]interface{}{"Waterloo,Australia", int64(1)},
		[]interface{}{"London,USA", int64(0)},
		[]interface{}{"London,USA", int64(0)},
		[]interface{}{"Odessa,USA", int64(0)},
		[]interface{}{"Warsaw,USA", int64(0)},
		[]interface{}{"Waterloo,USA", int64(0)},
	))
}

func TestOrderByCalculatedColumnWithAlias(t *testing.T) {
	g := NewGomegaWithT(t)
	rows := ExecuteSql(`
			select city || ',' || country as city, population/10000 as bucket 
 			from "../test-data/cities" order by bucket desc,city`).
		GetRows()

	columns := []string{"city", "bucket"}
	g.Expect(core.RowsToSlice(rows, columns...)).To(ContainElements(
		[]interface{}{"London,UK", int64(879)},
		[]interface{}{"Warsaw,Poland", int64(305)},
		[]interface{}{"Odesa,Ukraine", int64(101)},
		[]interface{}{"London,Canada", int64(42)},
		[]interface{}{"Waterloo,Canada", int64(12)},
		[]interface{}{"Dubrovnik,Croatia", int64(4)},
		[]interface{}{"Waterloo,Belgium", int64(3)},
		[]interface{}{"London,USA", int64(1)},
		[]interface{}{"Odessa,Canada", int64(1)},
		[]interface{}{"Waterloo,Australia", int64(1)},
		[]interface{}{"London,USA", int64(0)},
		[]interface{}{"London,USA", int64(0)},
		[]interface{}{"Odessa,USA", int64(0)},
		[]interface{}{"Warsaw,USA", int64(0)},
		[]interface{}{"Waterloo,USA", int64(0)},
	))
}

func TestGroupByCalculatedColumn(t *testing.T) {
	g := NewGomegaWithT(t)
	rows := ExecuteSql(
		`select count(*) as cnt, population/10000 as bucket 
				from "../test-data/cities" 
				order by 2, 1 
				group by 2`).
		GetRows()

	columns := []string{"cnt", "bucket"}
	g.Expect(core.RowsToSlice(rows, columns...)).To(ContainElements(
		[]interface{}{int64(5), int64(0)},
		[]interface{}{int64(3), int64(1)},
		[]interface{}{int64(1), int64(3)},
		[]interface{}{int64(1), int64(4)},
		[]interface{}{int64(1), int64(12)},
		[]interface{}{int64(1), int64(42)},
		[]interface{}{int64(1), int64(101)},
		[]interface{}{int64(1), int64(305)},
		[]interface{}{int64(1), int64(879)},
	))
}

func TestGroupByCalculatedColumnWithAlias(t *testing.T) {
	g := NewGomegaWithT(t)
	rows := ExecuteSql(
		`select count(*) as cnt, population/10000 as bucket 
				from "../test-data/cities" 
				order by 2, 1 
				group by bucket`).
		GetRows()

	columns := []string{"cnt", "bucket"}
	g.Expect(core.RowsToSlice(rows, columns...)).To(ContainElements(
		[]interface{}{int64(5), int64(0)},
		[]interface{}{int64(3), int64(1)},
		[]interface{}{int64(1), int64(3)},
		[]interface{}{int64(1), int64(4)},
		[]interface{}{int64(1), int64(12)},
		[]interface{}{int64(1), int64(42)},
		[]interface{}{int64(1), int64(101)},
		[]interface{}{int64(1), int64(305)},
		[]interface{}{int64(1), int64(879)},
	))
}
