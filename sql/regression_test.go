/*
 *    Copyright 2022 Oleksiy Voronin
 *
 *    Licensed under the Apache License, Version 2.0 (the "License");
 *    you may not use this file except in compliance with the License.
 *    You may obtain a copy of the License at
 *
 *        http://www.apache.org/licenses/LICENSE-2.0
 *
 *    Unless required by applicable law or agreed to in writing, software
 *    distributed under the License is distributed on an "AS IS" BASIS,
 *    WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 *    See the License for the specific language governing permissions and
 *    limitations under the License.
 *
 *    SPDX-License-Identifier: Apache-2.0
 *    SPDX-FileCopyrightText: (c) 2022 Oleksiy Voronin <ovoronin@gmail.com>
 */

package sql

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/uaraven/csql/core"
	"github.com/uaraven/csql/errors"

	. "github.com/onsi/gomega"
)

func writeCsv(t *testing.T, name string, content string) string {
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSelectRowIdColumn(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id,name\n1,x\n2,y\n")
	b := writeCsv(t, "b.csv", "aid,v\n1,p\n2,q\n")

	rows := ExecuteSql(`select __row_id, name from "` + a + `"`).GetRows()
	g.Expect(rows).To(HaveLen(2))
	g.Expect(rows[1].GetByIndex(1).Value()).To(Equal(int64(1)))
	g.Expect(rows[1].GetByIndex(2).Value()).To(Equal("y"))

	rows = ExecuteSql(`select a.id, __row_id from "` + a + `" a join "` + b + `" b on a.id = b.aid`).GetRows()
	g.Expect(rows).To(HaveLen(2))
}

func TestLimitZero(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n2\n3\n")

	g.Expect(ExecuteSql(`select id from "` + a + `" limit 0`).GetRows()).To(BeEmpty())
	g.Expect(ExecuteSql(`select id from "` + a + `" limit 2`).GetRows()).To(HaveLen(2))
	g.Expect(ExecuteSql(`select id from "` + a + `"`).GetRows()).To(HaveLen(3))
}

func TestOuterJoinRowIds(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n2\n3\n")
	b := writeCsv(t, "b.csv", "aid\n1\n1\n3\n")

	for _, kind := range []string{"left", "right", "full"} {
		rows := ExecuteSql(`select __row_id from "` + a + `" a ` + kind + ` join "` + b + `" b on a.id = b.aid`).GetRows()
		g.Expect(len(rows)).To(BeNumerically(">=", 3), kind)
		for idx, row := range rows {
			g.Expect(row.GetByIndex(1).Value()).To(Equal(int64(idx)), kind)
		}
	}
}

func TestFullJoinKeepsDuplicateUnmatchedRightRows(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n")
	b := writeCsv(t, "b.csv", "aid,v\n9,x\n9,x\n1,y\n")

	rows := ExecuteSql(`select * from "` + a + `" a full join "` + b + `" b on a.id = b.aid`).GetRows()
	g.Expect(rows).To(HaveLen(3))
}

func TestFloatPrecision(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "a\n0.1234567\n0.1234568\n1.5\n")

	rows := ExecuteSql(`select a from "` + a + `"`).GetRows()
	g.Expect(rows[0].GetByIndex(1).String()).To(Equal("0.1234567"))
	g.Expect(rows[2].GetByIndex(1).String()).To(Equal("1.5"))
	g.Expect(ExecuteSql(`select distinct a from "` + a + `"`).GetRows()).To(HaveLen(3))
	g.Expect(ExecuteSql(`select count(distinct a) from "` + a + `"`).GetRows()[0].GetByIndex(1).Value()).To(Equal(int64(3)))
}

func firstValue(ds interface{ GetRows() []core.Row }) interface{} {
	return ds.GetRows()[0].GetByIndex(1).Value()
}

func TestComparisonDoesNotHideErrors(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n")

	g.Expect(func() { ExecuteSql(`select id from "` + a + `" where nope = 1`) }).
		To(PanicWith(MatchError(ContainSubstring("unknown column"))))
	g.Expect(func() { ExecuteSql(`select id from "` + a + `" where id = 1/0`) }).
		ToNot(PanicWith(MatchError(ContainSubstring("Incompatible operand types"))))
}

func TestKeysDoNotCollide(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "a,b\n\"x-'y\",z\nx,\"y'-'z\"\n1,2\n\"1-2\",\n")

	g.Expect(ExecuteSql(`select distinct a, b from "` + a + `"`).GetRows()).To(HaveLen(4))
	g.Expect(ExecuteSql(`select a, b, count(*) from "` + a + `" group by a, b`).GetRows()).To(HaveLen(4))
}

func TestAggregatesSkipNulls(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "g,v,s\nx,1,b\nx,,a\nx,null,c\nx,3,\n")
	q := func(expr string) interface{} {
		return firstValue(ExecuteSql(`select ` + expr + ` from "` + a + `"`))
	}

	g.Expect(q("count(v)")).To(Equal(int64(2)))
	g.Expect(q("count(*)")).To(Equal(int64(4)))
	g.Expect(q("sum(v)")).To(Equal(int64(4)))
	g.Expect(q("avg(v)")).To(Equal(2.0))
	g.Expect(q("min(v)")).To(Equal(int64(1)))
	g.Expect(q("max(v)")).To(Equal(int64(3)))
	g.Expect(q("min(s)")).To(Equal("a"))
	g.Expect(q("max(s)")).To(Equal("c"))
}

func TestAggregatesOverNoRows(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id,v\n1,5\n")

	rows := ExecuteSql(`select count(*), sum(v), min(v), avg(v) from "` + a + `" where id = 99`).GetRows()
	g.Expect(rows).To(HaveLen(1))
	g.Expect(rows[0].GetByIndex(1).Value()).To(Equal(int64(0)))
	g.Expect(rows[0].GetByIndex(2).Type()).To(Equal(core.TypeNull))
	g.Expect(rows[0].GetByIndex(3).Type()).To(Equal(core.TypeNull))
	g.Expect(rows[0].GetByIndex(4).Type()).To(Equal(core.TypeNull))

	// GROUP BY over no rows has no groups
	g.Expect(ExecuteSql(`select id, count(*) from "` + a + `" where id = 99 group by id`).GetRows()).To(BeEmpty())
}

func TestDistinctWithGroupBy(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "g,v\nx,1\ny,1\nz,2\n")

	rows := ExecuteSql(`select distinct count(*) from "` + a + `" group by g`).GetRows()
	g.Expect(rows).To(HaveLen(1))
}

func TestTrailingGarbageIsRejected(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n2\n")
	src := `"` + a + `"`

	for _, q := range []string{
		`select id from ` + src + ` where id=1 garbage`,
		`select id from ` + src + `; garbage here`,
		`select id from ` + src + ` limit 1 where id = 1`,
		`select id from ` + src + ` ; ;`,
	} {
		g.Expect(func() { ExecuteSql(q) }).To(Panic(), q)
	}
	for _, q := range []string{
		`select id from ` + src,
		`select id from ` + src + `;`,
		`select id from ` + src + ` where id = 1;`,
	} {
		g.Expect(func() { ExecuteSql(q) }).ToNot(Panic(), q)
	}
}

func column(ds interface{ GetRows() []core.Row }, index int) []interface{} {
	result := make([]interface{}, 0)
	for _, row := range ds.GetRows() {
		result = append(result, row.GetByIndex(index).Value())
	}
	return result
}

func TestEmptyCellsAreNull(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id,v,s\n1,10,a\n2,,\n3,null,c\n")
	src := `"` + a + `"`

	g.Expect(column(ExecuteSql(`select id from `+src+` where v is null`), 1)).To(Equal([]interface{}{int64(2), int64(3)}))
	g.Expect(column(ExecuteSql(`select id from `+src+` where s is null`), 1)).To(Equal([]interface{}{int64(2)}))
	g.Expect(column(ExecuteSql(`select v + 1 from `+src), 1)).To(Equal([]interface{}{int64(11), nil, nil}))
	g.Expect(column(ExecuteSql(`select s || 'x' from `+src), 1)).To(Equal([]interface{}{"ax", nil, "cx"}))
	g.Expect(column(ExecuteSql(`select to_upper(s) from `+src), 1)).To(Equal([]interface{}{"A", nil, "C"}))
	g.Expect(column(ExecuteSql(`select coalesce(v, 0) from `+src), 1)).To(Equal([]interface{}{int64(10), int64(0), int64(0)}))
	g.Expect(firstValue(ExecuteSql(`select avg(v) from ` + src))).To(Equal(10.0))
}

func TestThreeValuedLogic(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id,v\n1,1\n2,\n3,5\n")
	src := `"` + a + `"`
	ids := func(where string) []interface{} {
		return column(ExecuteSql(`select id from `+src+` where `+where), 1)
	}

	g.Expect(ids(`v = 1`)).To(Equal([]interface{}{int64(1)}))
	g.Expect(ids(`not v = 1`)).To(Equal([]interface{}{int64(3)}))
	g.Expect(ids(`v <> 1`)).To(Equal([]interface{}{int64(3)}))
	g.Expect(ids(`not (v = 1 or v = 5)`)).To(BeEmpty())
	g.Expect(ids(`v = 1 or v is null`)).To(Equal([]interface{}{int64(1), int64(2)}))
	g.Expect(ids(`v = 99 and v is null`)).To(BeEmpty())
	g.Expect(ids(`not (v = 99 and v = 1)`)).To(Equal([]interface{}{int64(1), int64(3)}))
	g.Expect(ids(`not (v = 1 and 1 = 2)`)).To(Equal([]interface{}{int64(1), int64(2), int64(3)}))
	g.Expect(ids(`v in (1, 2.0)`)).To(Equal([]interface{}{int64(1)}))
	g.Expect(ids(`v not in (1, 2)`)).To(Equal([]interface{}{int64(3)}))
	g.Expect(ids(`v in (1, null)`)).To(Equal([]interface{}{int64(1)}))
	g.Expect(ids(`v not in (1, null)`)).To(BeEmpty())
	g.Expect(ids(`v between 1 and 5`)).To(Equal([]interface{}{int64(1), int64(3)}))
}

func TestGroupByKeepsFirstSeenOrder(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "g\nz\nb\nz\na\nq\nb\nm\n")

	expected := []interface{}{"z", "b", "a", "q", "m"}
	for i := 0; i < 20; i++ {
		g.Expect(column(ExecuteSql(`select g, count(*) from "`+a+`" group by g`), 1)).To(Equal(expected))
	}
}

func TestOrderBy(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id,v,s\n1,b,x\n2,,x\n3,2,y\n4,1.5,y\n5,a,z\n6,2,z\n")
	src := `"` + a + `"`
	ids := func(query string) []interface{} {
		return column(ExecuteSql(query), 1)
	}
	i := func(v ...int64) []interface{} {
		r := make([]interface{}, len(v))
		for idx, x := range v {
			r[idx] = x
		}
		return r
	}

	// NULL first, then numbers, then strings; ties keep the input order
	g.Expect(ids(`select id from ` + src + ` order by v`)).To(Equal(i(2, 4, 3, 6, 5, 1)))
	g.Expect(ids(`select id from ` + src + ` order by v desc`)).To(Equal(i(1, 5, 3, 6, 4, 2)))
	g.Expect(ids(`select id from ` + src + ` order by s desc, id desc`)).To(Equal(i(6, 5, 4, 3, 2, 1)))
	// order by a column that is not in the select list
	g.Expect(ids(`select s from ` + src + ` order by id desc limit 2`)).To(Equal([]interface{}{"z", "z"}))
	g.Expect(ids(`select id from ` + src + ` order by s desc, id limit 3`)).To(Equal(i(5, 6, 3)))
	// aliases and positions still work
	g.Expect(ids(`select id as k from ` + src + ` order by k desc limit 2`)).To(Equal(i(6, 5)))
	g.Expect(ids(`select id from ` + src + ` order by 1 desc limit 1`)).To(Equal(i(6)))
	// a position refers to the select list, never to a column of the source
	g.Expect(func() { ExecuteSql(`select id from ` + src + ` order by 2`) }).To(Panic())

	g.Expect(func() { ExecuteSql(`select id from ` + src + ` where id = 1 order by nope`) }).
		To(PanicWith(MatchError(ContainSubstring("unknown column"))))
}

func TestNullsAreExportedAsEmptyCells(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "a,b\n1,\nnull,x\n")
	out := filepath.Join(t.TempDir(), "out.csv")

	g.Expect(core.WriteDataSourceToFile(ExecuteSql(`select * from "`+a+`"`), out)).To(Succeed())
	content, err := os.ReadFile(out)
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(string(content)).To(Equal("a,b\n1,\n,x\n"))
}

func TestTempTableSelfJoin(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id,v\n1,x\n2,y\n3,z\n")
	ExecuteSql(`select * from "` + a + `" into temp self_tmp`)
	t.Cleanup(func() { delete(core.TableCache, "self_tmp") })

	g.Expect(ExecuteSql(`select x.id, y.id from self_tmp x join self_tmp y on x.id = y.id`).GetRows()).To(HaveLen(3))
	g.Expect(ExecuteSql(`select x.id, y.id from self_tmp x join self_tmp y on x.id < y.id`).GetRows()).To(HaveLen(3))
	g.Expect(ExecuteSql(`select * from self_tmp x cross join self_tmp y`).GetRows()).To(HaveLen(9))
	g.Expect(ExecuteSql(`select * from self_tmp x left join self_tmp y on x.id = y.id + 1`).GetRows()).To(HaveLen(3))
}

func TestTempTableNameAndAlias(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id,v\n1,x\n2,y\n")
	b := writeCsv(t, "b.csv", "id\n7\n8\n9\n")
	ExecuteSql(`select * from "` + a + `" into temp alias_tmp`)
	t.Cleanup(func() { delete(core.TableCache, "alias_tmp") })

	// the temp table can be referred to by its name and by an alias
	g.Expect(ExecuteSql(`select alias_tmp.id from alias_tmp`).GetRows()).To(HaveLen(2))
	g.Expect(ExecuteSql(`select t.id from alias_tmp t`).GetRows()).To(HaveLen(2))
	// an alias equal to the name of a temp table does not replace the file
	g.Expect(ExecuteSql(`select id from "` + b + `" alias_tmp`).GetRows()).To(HaveLen(3))
	// ...and a file with the same base name as a temp table is a file
	g.Expect(ExecuteSql(`select id from "` + b + `"`).GetRows()).To(HaveLen(3))
}

func TestLastResultCanBeQueried(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n2\n3\n")

	ExecuteSql(`select id from "` + a + `" where id > 1`)
	g.Expect(ExecuteSql(`select id from ".last"`).GetRows()).To(HaveLen(2))
	g.Expect(ExecuteSql(`select id from ".last"`).GetRows()).To(HaveLen(2))
}

func TestStringLiteralUnescaping(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n")
	src := `"` + a + `"`

	for literal, expected := range map[string]string{
		`'abc'`:    "abc",
		`'it''s'`:  "it's",
		`'abc'''`:  "abc'",
		`'''a'`:    "'a",
		`''''`:     "'",
		`''`:       "",
		`'a''''b'`: "a''b",
	} {
		rows := ExecuteSql(`select ` + literal + ` as v from ` + src).GetRows()
		g.Expect(rows[0].GetByIndex(1).Value()).To(Equal(expected), literal)
	}
	// the literal can be compared with data that contains quotes
	b := writeCsv(t, "b.csv", "name\nit's\nplain\n")
	g.Expect(ExecuteSql(`select name from "` + b + `" where name = 'it''s'`).GetRows()).To(HaveLen(1))
}

func TestQuotedIdentifierUnescaping(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "\"a\"\"b\",plain\n1,2\n")

	rows := ExecuteSql(`select "a""b" from "` + a + `"`).GetRows()
	g.Expect(rows).To(HaveLen(1))
	g.Expect(rows[0].GetByIndex(1).Value()).To(Equal(int64(1)))
	g.Expect(ExecuteSql(`select "plain" from "` + a + `"`).GetRows()[0].GetByIndex(1).Value()).To(Equal(int64(2)))
}

func TestUnionIsLeftAssociative(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "v\n1\n1\n")
	src := `"` + a + `"`

	// (A UNION ALL B) UNION C removes duplicates from everything, A UNION ALL (B UNION C) would keep two rows
	rows := ExecuteSql(`select v from ` + src + ` union all select v from ` + src + ` union select v from ` + src).GetRows()
	g.Expect(rows).To(HaveLen(1))

	// (A UNION B) UNION ALL C
	rows = ExecuteSql(`select v from ` + src + ` union select v from ` + src + ` union all select v from ` + src).GetRows()
	g.Expect(rows).To(HaveLen(3))
	for i, r := range rows {
		g.Expect(r.Id()).To(Equal(i))
	}
}

func TestUnionIgnoresColumnNames(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n")
	src := `"` + a + `"`

	ds := ExecuteSql(`select 'a' from ` + src + ` union select 'b' from ` + src)
	g.Expect(ds.GetRows()).To(HaveLen(2))
	g.Expect(func() {
		ExecuteSql(`select 'a', 'c' from ` + src + ` union select 'b' from ` + src)
	}).To(Panic())
}

func TestClauseOrder(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "k,v\nx,1\nx,2\ny,5\n")
	src := `"` + a + `"`

	standard := ExecuteSql(`select k, sum(v) as s from ` + src + ` group by k having sum(v) > 2 order by s desc limit 5`).GetRows()
	legacy := ExecuteSql(`select k, sum(v) as s from ` + src + ` order by s desc limit 5 group by k having sum(v) > 2`).GetRows()
	g.Expect(standard).To(HaveLen(2))
	g.Expect(legacy).To(HaveLen(2))
	g.Expect(standard[0].GetByIndex(1).Value()).To(Equal("y"))
	g.Expect(legacy[0].GetByIndex(1).Value()).To(Equal("y"))
	g.Expect(ExecuteSql(`select k from ` + src + ` limit 1 group by k`).GetRows()).To(HaveLen(1))
}

func TestMultipleCommaSources(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "a\n1\n2\n")
	b := writeCsv(t, "b.csv", "b\n3\n")
	c := writeCsv(t, "c.csv", "c\n4\n")
	d := writeCsv(t, "d.csv", "d\n1\n")

	rows := ExecuteSql(`select a, b, c from "` + a + `", "` + b + `", "` + c + `"`).GetRows()
	g.Expect(rows).To(HaveLen(2))

	// the last source keeps its join
	rows = ExecuteSql(`select a, b, c, d from "` + a + `", "` + b + `", "` + c + `" x join "` + d + `" y on x.c = y.d + 3`).GetRows()
	g.Expect(rows).To(HaveLen(2))
}

func TestHugeLimitAndErrorLocation(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n2\n")
	src := `"` + a + `"`

	g.Expect(ExecuteSql(`select id from ` + src + ` limit 99999999999`).GetRows()).To(HaveLen(2))

	defer func() {
		err := recover()
		csqlErr, ok := err.(*errors.CsqlError)
		g.Expect(ok).To(BeTrue(), "limit error must be a CsqlError, got %T", err)
		g.Expect(csqlErr.Location).ToNot(BeNil())
	}()
	ExecuteSql(`select id from ` + src + ` limit 1.5`)
}

func TestDottedColumnNames(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "unit.price,qty\n10,2\n")
	src := `"` + a + `"`

	rows := ExecuteSql(`select "unit.price" from ` + src).GetRows()
	g.Expect(rows[0].GetByIndex(1).Value()).To(Equal(int64(10)))
	rows = ExecuteSql(`select t."unit.price" from ` + src + ` t`).GetRows()
	g.Expect(rows[0].GetByIndex(1).Value()).To(Equal(int64(10)))
}

func TestAmbiguousColumnHasLocation(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "id\n1\n")
	src := `"` + a + `"`

	defer func() {
		csqlErr, ok := recover().(*errors.CsqlError)
		g.Expect(ok).To(BeTrue())
		g.Expect(csqlErr.Message).To(ContainSubstring("ambiguous"))
		g.Expect(csqlErr.Location).ToNot(BeNil())
	}()
	ExecuteSql(`select id from ` + src + ` x join ` + src + ` y on x.id = y.id`)
}

func TestEqualNumbersHaveEqualKeys(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "v\n1\n1.0\n-0.0\n0\n1.5\n")
	src := `"` + a + `"`

	g.Expect(ExecuteSql(`select v from ` + src + ` where v = 1`).GetRows()).To(HaveLen(2))
	g.Expect(ExecuteSql(`select v, count(*) from ` + src + ` group by v`).GetRows()).To(HaveLen(3))
	g.Expect(ExecuteSql(`select distinct v from ` + src).GetRows()).To(HaveLen(3))
	g.Expect(firstValue(ExecuteSql(`select count(distinct v) from ` + src))).To(Equal(int64(3)))
	g.Expect(ExecuteSql(`select 1 from ` + src + ` where v = 1.5 union select 1.0 from ` + src + ` where v = 1.5`).GetRows()).
		To(HaveLen(1))
}

func TestUnionChecksColumnTypes(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "v,w,s\n1,2.5,x\n,3,y\n")
	src := `"` + a + `"`

	// int and float columns are compatible, and NULLs are compatible with anything
	g.Expect(ExecuteSql(`select v from ` + src + ` union all select w from ` + src).GetRows()).To(HaveLen(4))
	g.Expect(ExecuteSql(`select s from ` + src + ` union all select v from ` + src + ` where v is null`).GetRows()).
		To(HaveLen(3))
	g.Expect(func() { ExecuteSql(`select v from ` + src + ` union select s from ` + src) }).
		To(PanicWith(MatchError(ContainSubstring("column 1 in UNION"))))

	// rows of every select are read by the column names of the first select
	rows := ExecuteSql(`select v from ` + src + ` where v = 1 union all select w as other from ` + src + ` where w = 3`).GetRows()
	g.Expect(rows).To(HaveLen(2))
	for _, row := range rows {
		g.Expect(row.Get("v").IsPresent()).To(BeTrue())
	}
}

func TestOrderingIncomparableValuesIsAnError(t *testing.T) {
	g := NewGomegaWithT(t)
	a := writeCsv(t, "a.csv", "zip\n12345\n02134\n")
	src := `"` + a + `"`

	for _, op := range []string{">", "<", ">=", "<=", "=", "<>"} {
		g.Expect(func() { ExecuteSql(`select zip from ` + src + ` where zip ` + op + ` 10000`) }).
			To(PanicWith(MatchError(ContainSubstring("cannot compare"))), op)
	}
	// IN lists can mix types, items that cannot be compared do not match
	g.Expect(ExecuteSql(`select zip from ` + src + ` where zip in (12345, 'x')`).GetRows()).To(HaveLen(1))
	// numeric-looking strings are still compared as numbers
	g.Expect(ExecuteSql(`select zip from ` + src + ` where zip = '12345'`).GetRows()).To(HaveLen(1))
}
