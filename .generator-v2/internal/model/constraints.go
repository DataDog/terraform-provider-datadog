package model

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func cloneInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneFloat64Ptr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

type numericBound struct {
	value     float64
	exclusive bool
}

func validFiniteFloat(p *float64) (float64, bool) {
	if p == nil || math.IsNaN(*p) || math.IsInf(*p, 0) {
		return 0, false
	}
	return *p, true
}

func effectiveLowerBound(s *Schema) *numericBound {
	if s == nil {
		return nil
	}
	minVal, hasMin := validFiniteFloat(s.Minimum)
	exMin, hasExMin := validFiniteFloat(s.ExclusiveMinimum)
	switch {
	case !hasMin && !hasExMin:
		return nil
	case hasMin && !hasExMin:
		return &numericBound{value: minVal, exclusive: false}
	case !hasMin && hasExMin:
		return &numericBound{value: exMin, exclusive: true}
	case exMin >= minVal:
		return &numericBound{value: exMin, exclusive: true}
	default:
		return &numericBound{value: minVal, exclusive: false}
	}
}

func effectiveUpperBound(s *Schema) *numericBound {
	if s == nil {
		return nil
	}
	maxVal, hasMax := validFiniteFloat(s.Maximum)
	exMax, hasExMax := validFiniteFloat(s.ExclusiveMaximum)
	switch {
	case !hasMax && !hasExMax:
		return nil
	case hasMax && !hasExMax:
		return &numericBound{value: maxVal, exclusive: false}
	case !hasMax && hasExMax:
		return &numericBound{value: exMax, exclusive: true}
	case exMax <= maxVal:
		return &numericBound{value: exMax, exclusive: true}
	default:
		return &numericBound{value: maxVal, exclusive: false}
	}
}

func setLowerBound(s *Schema, b *numericBound) {
	s.Minimum = nil
	s.ExclusiveMinimum = nil
	if b == nil {
		return
	}
	v := b.value
	if b.exclusive {
		s.ExclusiveMinimum = &v
	} else {
		s.Minimum = &v
	}
}

func setUpperBound(s *Schema, b *numericBound) {
	s.Maximum = nil
	s.ExclusiveMaximum = nil
	if b == nil {
		return
	}
	v := b.value
	if b.exclusive {
		s.ExclusiveMaximum = &v
	} else {
		s.Maximum = &v
	}
}

func tightenInt64Lower(a, b *int64) *int64 {
	if a == nil {
		return cloneInt64Ptr(b)
	}
	if b == nil {
		return cloneInt64Ptr(a)
	}
	if *b > *a {
		return cloneInt64Ptr(b)
	}
	return cloneInt64Ptr(a)
}

func tightenInt64Upper(a, b *int64) *int64 {
	if a == nil {
		return cloneInt64Ptr(b)
	}
	if b == nil {
		return cloneInt64Ptr(a)
	}
	if *b < *a {
		return cloneInt64Ptr(b)
	}
	return cloneInt64Ptr(a)
}

func tightenNumericLower(a, b *numericBound) *numericBound {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if b.value > a.value {
		return b
	}
	if a.value > b.value {
		return a
	}
	return &numericBound{value: a.value, exclusive: a.exclusive || b.exclusive}
}

func tightenNumericUpper(a, b *numericBound) *numericBound {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if b.value < a.value {
		return b
	}
	if a.value < b.value {
		return a
	}
	return &numericBound{value: a.value, exclusive: a.exclusive || b.exclusive}
}

// IntersectValidationConstraints folds other's OpenAPI validation constraints
// into dst by taking the tighter bound (used for allOf and oneOf sibling
// composition, where both schemas must hold simultaneously).
func IntersectValidationConstraints(dst, other *Schema) {
	if dst == nil || other == nil {
		return
	}
	switch dst.Kind {
	case SchemaKindPrimitive:
		dst.MinLength = tightenInt64Lower(dst.MinLength, other.MinLength)
		dst.MaxLength = tightenInt64Upper(dst.MaxLength, other.MaxLength)
		setValidationPatterns(dst, append(validationPatterns(dst), validationPatterns(other)...))
		setLowerBound(dst, tightenNumericLower(effectiveLowerBound(dst), effectiveLowerBound(other)))
		setUpperBound(dst, tightenNumericUpper(effectiveUpperBound(dst), effectiveUpperBound(other)))
	case SchemaKindArray:
		dst.MinItems = tightenInt64Lower(dst.MinItems, other.MinItems)
		dst.MaxItems = tightenInt64Upper(dst.MaxItems, other.MaxItems)
	case SchemaKindMap:
		dst.MinProperties = tightenInt64Lower(dst.MinProperties, other.MinProperties)
		dst.MaxProperties = tightenInt64Upper(dst.MaxProperties, other.MaxProperties)
	}
}

// validationPatterns returns a detached, deterministic set of simultaneous
// regex constraints. Keep each expression separate: their intersection need
// not be expressible as a single RE2 pattern.
func validationPatterns(s *Schema) []string {
	patterns := append([]string(nil), s.AdditionalPatterns...)
	if s.Pattern != "" {
		patterns = append(patterns, s.Pattern)
	}
	return sortedUniqueStrings(patterns)
}

func setValidationPatterns(s *Schema, patterns []string) {
	patterns = sortedUniqueStrings(patterns)
	s.Pattern = ""
	s.AdditionalPatterns = nil
	if len(patterns) > 0 {
		s.Pattern = patterns[0]
		s.AdditionalPatterns = append([]string(nil), patterns[1:]...)
	}
}

func copyValidationConstraints(dst, src *Schema) {
	if dst == nil || src == nil {
		return
	}
	switch dst.Kind {
	case SchemaKindPrimitive:
		switch dst.Type {
		case "string":
			dst.MinLength = cloneInt64Ptr(src.MinLength)
			dst.MaxLength = cloneInt64Ptr(src.MaxLength)
			dst.Pattern = src.Pattern
			dst.AdditionalPatterns = append([]string(nil), src.AdditionalPatterns...)
		case "integer", "number":
			setLowerBound(dst, effectiveLowerBound(src))
			setUpperBound(dst, effectiveUpperBound(src))
		}
	case SchemaKindArray:
		dst.MinItems = cloneInt64Ptr(src.MinItems)
		dst.MaxItems = cloneInt64Ptr(src.MaxItems)
	case SchemaKindMap:
		dst.MinProperties = cloneInt64Ptr(src.MinProperties)
		dst.MaxProperties = cloneInt64Ptr(src.MaxProperties)
	}
}

func widenInt64Lower(a, b *int64) (*int64, bool) {
	if a == nil && b == nil {
		return nil, false
	}
	if a == nil || b == nil {
		return nil, true
	}
	if *a == *b {
		return cloneInt64Ptr(a), false
	}
	if *a < *b {
		return cloneInt64Ptr(a), true
	}
	return cloneInt64Ptr(b), true
}

func widenInt64Upper(a, b *int64) (*int64, bool) {
	if a == nil && b == nil {
		return nil, false
	}
	if a == nil || b == nil {
		return nil, true
	}
	if *a == *b {
		return cloneInt64Ptr(a), false
	}
	if *a > *b {
		return cloneInt64Ptr(a), true
	}
	return cloneInt64Ptr(b), true
}

func widenNumericLower(a, b *numericBound) (*numericBound, bool) {
	if a == nil && b == nil {
		return nil, false
	}
	if a == nil || b == nil {
		return nil, true
	}
	if a.value == b.value && a.exclusive == b.exclusive {
		return &numericBound{value: a.value, exclusive: a.exclusive}, false
	}
	if a.value < b.value {
		return &numericBound{value: a.value, exclusive: a.exclusive}, true
	}
	if b.value < a.value {
		return &numericBound{value: b.value, exclusive: b.exclusive}, true
	}
	return &numericBound{value: a.value, exclusive: a.exclusive && b.exclusive}, true
}

func widenNumericUpper(a, b *numericBound) (*numericBound, bool) {
	if a == nil && b == nil {
		return nil, false
	}
	if a == nil || b == nil {
		return nil, true
	}
	if a.value == b.value && a.exclusive == b.exclusive {
		return &numericBound{value: a.value, exclusive: a.exclusive}, false
	}
	if a.value > b.value {
		return &numericBound{value: a.value, exclusive: a.exclusive}, true
	}
	if b.value > a.value {
		return &numericBound{value: b.value, exclusive: b.exclusive}, true
	}
	return &numericBound{value: a.value, exclusive: a.exclusive && b.exclusive}, true
}

// reconcileValidationConstraints copies or widens validation constraints from
// the Create and Update request bodies onto out, ignoring the Read response
// body. When both Create and Update are present and disagree, bounds are
// widened and one info diagnostic is recorded.
func (m *resourceMerger) reconcileValidationConstraints(out, create, update *Schema, path string) {
	switch {
	case create == nil && update == nil:
		return
	case create != nil && update == nil:
		copyValidationConstraints(out, create)
		return
	case create == nil && update != nil:
		copyValidationConstraints(out, update)
		return
	}

	disagreed := false
	switch out.Kind {
	case SchemaKindPrimitive:
		switch out.Type {
		case "string":
			var d1, d2 bool
			out.MinLength, d1 = widenInt64Lower(create.MinLength, update.MinLength)
			out.MaxLength, d2 = widenInt64Upper(create.MaxLength, update.MaxLength)
			disagreed = d1 || d2
			createPatterns, updatePatterns := validationPatterns(create), validationPatterns(update)
			// A shared schema must accept either writable role. Only checks
			// common to both conjunctions are safe to retain when widening.
			setValidationPatterns(out, intersectStrings(createPatterns, updatePatterns))
			disagreed = disagreed || !slices.Equal(createPatterns, updatePatterns)
		case "integer", "number":
			lower, d1 := widenNumericLower(effectiveLowerBound(create), effectiveLowerBound(update))
			upper, d2 := widenNumericUpper(effectiveUpperBound(create), effectiveUpperBound(update))
			setLowerBound(out, lower)
			setUpperBound(out, upper)
			disagreed = d1 || d2
		}
	case SchemaKindArray:
		var d1, d2 bool
		out.MinItems, d1 = widenInt64Lower(create.MinItems, update.MinItems)
		out.MaxItems, d2 = widenInt64Upper(create.MaxItems, update.MaxItems)
		disagreed = d1 || d2
	case SchemaKindMap:
		var d1, d2 bool
		out.MinProperties, d1 = widenInt64Lower(create.MinProperties, update.MinProperties)
		out.MaxProperties, d2 = widenInt64Upper(create.MaxProperties, update.MaxProperties)
		disagreed = d1 || d2
	}

	if disagreed {
		m.diagnostics = append(m.diagnostics, Diagnostic{
			Severity: SeverityInfo,
			Message: fmt.Sprintf(
				"resource schema merge: reconciled validation constraint difference between create and update bodies at %q by widening bounds",
				path,
			),
		})
	}
}

// BuildPrimitiveValidators maps a primitive schema's OpenAPI validation
// constraints (minLength, maxLength, pattern, minimum, maximum,
// exclusiveMinimum, exclusiveMaximum) to Terraform Plugin Framework validator
// specs. Redundant constraints on enums and uuid/date-time formats are skipped,
// and non-RE2 regex patterns or contradictory bounds are skipped with a warning
// diagnostic.
func BuildPrimitiveValidators(s *Schema, path string) ([]ValidatorSpec, []Diagnostic) {
	if s == nil || s.Kind != SchemaKindPrimitive {
		return nil, nil
	}
	switch s.Type {
	case "string":
		return buildStringValidators(s, path)
	case "integer":
		return buildInt64Validators(s, path)
	case "number":
		return buildFloat64Validators(s, path)
	default:
		return nil, nil
	}
}

func buildStringValidators(s *Schema, path string) ([]ValidatorSpec, []Diagnostic) {
	if isStringEnum(s) || s.Format == "uuid" || s.Format == "date-time" {
		return nil, nil
	}

	var specs []ValidatorSpec
	var diags []Diagnostic

	minLen := nonNegativeInt64Ptr(s.MinLength)
	maxLen := nonNegativeInt64Ptr(s.MaxLength)
	switch {
	case minLen != nil && maxLen != nil && *minLen > *maxLen:
		diags = append(diags, Diagnostic{
			Severity: SeverityWarning,
			Message:  fmt.Sprintf("attribute %q: skipping contradictory string length bounds minLength=%d > maxLength=%d", path, *minLen, *maxLen),
		})
	case minLen != nil && *minLen > 0 && maxLen != nil:
		specs = append(specs, ValidatorSpec{
			Name: "stringvalidator.UTF8LengthBetween",
			Args: []string{strconv.FormatInt(*minLen, 10), strconv.FormatInt(*maxLen, 10)},
		})
	case minLen != nil && *minLen > 0:
		specs = append(specs, ValidatorSpec{
			Name: "stringvalidator.UTF8LengthAtLeast",
			Args: []string{strconv.FormatInt(*minLen, 10)},
		})
	case maxLen != nil:
		specs = append(specs, ValidatorSpec{
			Name: "stringvalidator.UTF8LengthAtMost",
			Args: []string{strconv.FormatInt(*maxLen, 10)},
		})
	}

	for _, pattern := range validationPatterns(s) {
		if _, err := regexp.Compile(pattern); err != nil {
			diags = append(diags, Diagnostic{
				Severity: SeverityWarning,
				Message:  fmt.Sprintf("attribute %q: skipping OpenAPI pattern %q because it is not valid RE2: %v", path, pattern, err),
			})
		} else {
			specs = append(specs, ValidatorSpec{
				Name: "stringvalidator.RegexMatches",
				Args: []string{"regexp.MustCompile(" + strconv.Quote(pattern) + ")", `""`},
			})
		}
	}

	return specs, diags
}

// maxInt64PlusOne is 2^63, the exact float64 value immediately above math.MaxInt64.
var maxInt64PlusOne = math.Ldexp(1, 63)

func buildInt64Validators(s *Schema, path string) ([]ValidatorSpec, []Diagnostic) {
	if len(s.Enum) > 0 {
		return nil, nil
	}
	lower := effectiveLowerBound(s)
	upper := effectiveUpperBound(s)
	if lower == nil && upper == nil {
		return nil, nil
	}

	var minVal, maxVal *int64
	if lower != nil {
		if lower.exclusive {
			if lower.value >= float64(math.MaxInt64) || math.Floor(lower.value) >= float64(math.MaxInt64) {
				return nil, []Diagnostic{{
					Severity: SeverityWarning,
					Message:  fmt.Sprintf("attribute %q: skipping impossible integer exclusiveMinimum %g", path, lower.value),
				}}
			}
			if lower.value >= float64(math.MinInt64) {
				fl := math.Floor(lower.value)
				if fl+1 < maxInt64PlusOne {
					v := int64(fl) + 1
					minVal = &v
				}
			}
		} else {
			if lower.value >= maxInt64PlusOne {
				return nil, []Diagnostic{{
					Severity: SeverityWarning,
					Message:  fmt.Sprintf("attribute %q: skipping impossible integer minimum %g", path, lower.value),
				}}
			}
			if lower.value > float64(math.MinInt64) {
				c := math.Ceil(lower.value)
				if c >= maxInt64PlusOne {
					return nil, []Diagnostic{{
						Severity: SeverityWarning,
						Message:  fmt.Sprintf("attribute %q: skipping impossible integer minimum %g", path, lower.value),
					}}
				}
				v := int64(c)
				minVal = &v
			}
		}
	}

	if upper != nil {
		if upper.exclusive {
			if upper.value <= float64(math.MinInt64) {
				return nil, []Diagnostic{{
					Severity: SeverityWarning,
					Message:  fmt.Sprintf("attribute %q: skipping impossible integer exclusiveMaximum %g", path, upper.value),
				}}
			}
			if upper.value < maxInt64PlusOne {
				v := int64(math.Ceil(upper.value)) - 1
				maxVal = &v
			}
		} else {
			if upper.value < float64(math.MinInt64) {
				return nil, []Diagnostic{{
					Severity: SeverityWarning,
					Message:  fmt.Sprintf("attribute %q: skipping impossible integer maximum %g", path, upper.value),
				}}
			}
			if upper.value < maxInt64PlusOne {
				v := int64(math.Floor(upper.value))
				maxVal = &v
			}
		}
	}

	switch {
	case minVal != nil && maxVal != nil && *minVal > *maxVal:
		return nil, []Diagnostic{{
			Severity: SeverityWarning,
			Message:  fmt.Sprintf("attribute %q: skipping contradictory integer bounds min=%d > max=%d", path, *minVal, *maxVal),
		}}
	case minVal != nil && maxVal != nil:
		return []ValidatorSpec{{
			Name: "int64validator.Between",
			Args: []string{strconv.FormatInt(*minVal, 10), strconv.FormatInt(*maxVal, 10)},
		}}, nil
	case minVal != nil:
		return []ValidatorSpec{{
			Name: "int64validator.AtLeast",
			Args: []string{strconv.FormatInt(*minVal, 10)},
		}}, nil
	case maxVal != nil:
		return []ValidatorSpec{{
			Name: "int64validator.AtMost",
			Args: []string{strconv.FormatInt(*maxVal, 10)},
		}}, nil
	default:
		return nil, nil
	}
}

func buildFloat64Validators(s *Schema, path string) ([]ValidatorSpec, []Diagnostic) {
	lower := effectiveLowerBound(s)
	upper := effectiveUpperBound(s)
	if lower == nil && upper == nil {
		return nil, nil
	}
	if lower != nil && upper != nil {
		if lower.value > upper.value || (lower.value == upper.value && (lower.exclusive || upper.exclusive)) {
			return nil, []Diagnostic{{
				Severity: SeverityWarning,
				Message:  fmt.Sprintf("attribute %q: skipping contradictory numeric bounds lower=%g upper=%g", path, lower.value, upper.value),
			}}
		}
		if !lower.exclusive && !upper.exclusive {
			return []ValidatorSpec{{
				Name: "float64validator.Between",
				Args: []string{formatFloat64Literal(lower.value), formatFloat64Literal(upper.value)},
			}}, nil
		}
	}

	var specs []ValidatorSpec
	if lower != nil {
		name := "float64validator.AtLeast"
		if lower.exclusive {
			name = "validators.Float64GreaterThan"
		}
		specs = append(specs, ValidatorSpec{
			Name: name,
			Args: []string{formatFloat64Literal(lower.value)},
		})
	}
	if upper != nil {
		name := "float64validator.AtMost"
		if upper.exclusive {
			name = "validators.Float64LessThan"
		}
		specs = append(specs, ValidatorSpec{
			Name: name,
			Args: []string{formatFloat64Literal(upper.value)},
		})
	}
	return specs, nil
}

func formatFloat64Literal(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func nonNegativeInt64Ptr(p *int64) *int64 {
	if p == nil || *p < 0 {
		return nil
	}
	return p
}

// BuildCollectionSizeValidators maps a list, set, or map schema's OpenAPI size
// constraints (minItems/maxItems or minProperties/maxProperties) to
// listvalidator/setvalidator/mapvalidator Size* specs.
func BuildCollectionSizeValidators(s *Schema, goType, path string) ([]ValidatorSpec, []Diagnostic) {
	if s == nil {
		return nil, nil
	}
	var rawMin, rawMax *int64
	switch s.Kind {
	case SchemaKindArray:
		rawMin, rawMax = s.MinItems, s.MaxItems
	case SchemaKindMap:
		rawMin, rawMax = s.MinProperties, s.MaxProperties
	default:
		return nil, nil
	}

	minSize := nonNegativeInt64Ptr(rawMin)
	maxSize := nonNegativeInt64Ptr(rawMax)
	pkg := strings.ToLower(FrameworkTypeName(goType)) + "validator"

	switch {
	case minSize != nil && maxSize != nil && *minSize > *maxSize:
		return nil, []Diagnostic{{
			Severity: SeverityWarning,
			Message:  fmt.Sprintf("attribute %q: skipping contradictory collection size bounds min=%d > max=%d", path, *minSize, *maxSize),
		}}
	case minSize != nil && *minSize > 0 && maxSize != nil:
		return []ValidatorSpec{{
			Name: pkg + ".SizeBetween",
			Args: []string{strconv.FormatInt(*minSize, 10), strconv.FormatInt(*maxSize, 10)},
		}}, nil
	case minSize != nil && *minSize > 0:
		return []ValidatorSpec{{
			Name: pkg + ".SizeAtLeast",
			Args: []string{strconv.FormatInt(*minSize, 10)},
		}}, nil
	case maxSize != nil:
		return []ValidatorSpec{{
			Name: pkg + ".SizeAtMost",
			Args: []string{strconv.FormatInt(*maxSize, 10)},
		}}, nil
	default:
		return nil, nil
	}
}
