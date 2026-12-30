package domain

// TargetTotalBP returns the total of the category targets in basis
// points. The spread needs a total of 10000, which is 100%.
func TargetTotalBP(categories []Category) int64 {
	var total int64
	for _, c := range categories {
		total += c.TargetBP
	}
	return total
}
