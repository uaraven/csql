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
	"github.com/uaraven/csql/funky"
	"strings"
)

type inCondition struct {
	left  Evaluator
	right []Evaluator
}

func NewInList(left Evaluator, right []Evaluator) Evaluator {
	return &inCondition{
		left:  left,
		right: right,
	}
}

func (ie inCondition) String() string {
	rightS := funky.Map(ie.right, func(re Evaluator) string {
		return re.String()
	})
	return fmt.Sprintf("%s IN (%s)", ie.left, strings.Join(rightS, ", "))
}

func (ie inCondition) Evaluate(context EvaluationContext) Value {
	left := ie.left.Evaluate(context)
	if left.Type() == TypeNull {
		return NewNullValue()
	}
	eq := ComparisonCondition{operator: equal}
	sawNull := false
	for _, item := range ie.right {
		v := item.Evaluate(context)
		if v.Type() == TypeNull {
			sawNull = true
		} else if found, _ := eq.tryCompareValues(left, v); found {
			// list items that cannot be compared with the value do not match, so the list can have mixed types
			return ValueTrue
		}
	}
	if sawNull {
		return NewNullValue()
	}
	return ValueFalse
}
