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

package core

import (
	"fmt"
	mapset "github.com/deckarep/golang-set/v2"
	"github.com/uaraven/csql/funky"
	"strings"
)

func NewUnion(ds1, ds2 DataSource) DataSource {
	unionDs := NewUnionAll(ds1, ds2)
	return NewMemDataSource(unionDs.GetName(), unionDs.Header().ColumnsMetadata(), performDistinct(unionDs))
}

func NewUnionAll(ds1, ds2 DataSource) DataSource {
	first := ds1
	ensureSameProjection(first, ds2)

	return combineRows([]DataSource{ds1, ds2})
}

// NewDistinct removes duplicate rows from the datasource
func NewDistinct(ds DataSource) DataSource {
	return NewMemDataSource(ds.GetName(), ds.Header().ColumnsMetadata(), performDistinct(ds))
}

func performDistinct(ds DataSource) []Row {
	keySet := mapset.NewThreadUnsafeSet[string]()
	result := make([]Row, 0)
	srcRow := ds.NextRow()
	counter := 0

	for srcRow != nil {
		if !keySet.Contains(srcRow.Key()) {
			result = append(result, newRowWithId(counter, ds.Header(), srcRow.Values()))
			counter++
			keySet.Add(srcRow.Key())
		}
		srcRow = ds.NextRow()
	}
	return result
}

// combineRows concatenates the rows of the datasources. The result takes its columns from the first datasource,
// and all rows use the result's header, so columns are found by the same names in every row.
func combineRows(datasources []DataSource) DataSource {
	columns := datasources[0].Header().ColumnsMetadata()
	header := dataSourceHeader{columns: columns}
	counter := 0
	result := make([]Row, 0)
	for _, ds := range datasources {
		rows := ReadAllRows(ds)
		for _, row := range rows {
			result = append(result, newRowWithId(counter, header, row.Values()))
			counter++
		}
	}
	names := funky.Map(datasources, func(ds DataSource) string {
		return ds.GetName()
	})
	unionName := strings.Join(names, " UNION ")

	return NewMemDataSource(unionName, columns, result)
}

func ensureSameProjection(first DataSource, other DataSource) {
	// like in standard SQL the column names do not have to match, the result takes the names from the first select
	projectionFirst := getProjection(first.Header().ColumnsMetadata())
	projectionOther := getProjection(other.Header().ColumnsMetadata())
	if len(projectionFirst) != len(projectionOther) {
		panic(fmt.Errorf("different columns in UNION: %v", projectionOther))
	}
	kindsFirst := columnKinds(first)
	kindsOther := columnKinds(other)
	for idx := range kindsFirst {
		if kindsFirst[idx] != mixedKind && kindsOther[idx] != mixedKind && kindsFirst[idx] != kindsOther[idx] {
			panic(fmt.Errorf("column %d in UNION has %s values in the first select and %s values in the second",
				idx+1, kindName(kindsFirst[idx]), kindName(kindsOther[idx])))
		}
	}
}

// mixedKind is the kind of a column that has values of several kinds, or only NULLs. It is compatible with any kind.
const mixedKind = TypeNull

// columnKinds returns the kind of the values in each column: TypeFloat for numbers, TypeString or TypeBoolean.
func columnKinds(ds DataSource) []DataType {
	kinds := make([]DataType, ds.Header().ColumnCount())
	seen := make([]bool, len(kinds))
	for _, row := range ReadAllRows(ds) {
		for idx, v := range row.Values() {
			kind := v.Type()
			if kind == TypeNull {
				continue
			}
			if kind == TypeInt {
				kind = TypeFloat
			}
			if !seen[idx] {
				kinds[idx] = kind
				seen[idx] = true
			} else if kinds[idx] != kind {
				kinds[idx] = mixedKind
			}
		}
	}
	for idx := range kinds {
		if !seen[idx] {
			kinds[idx] = mixedKind
		}
	}
	return kinds
}

func kindName(kind DataType) string {
	switch kind {
	case TypeFloat:
		return "numeric"
	case TypeString:
		return "string"
	default:
		return "boolean"
	}
}

func getProjection(columns []ColumnMetadata) []string {
	return funky.Map(columns, func(cm ColumnMetadata) string {
		return cm.Name()
	})
}
